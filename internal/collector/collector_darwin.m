#import "collector_darwin.h"
#import <AppKit/AppKit.h>
#import <Carbon/Carbon.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#import <os/lock.h>
#import <string.h>

extern bool CGPreflightListenEventAccess(void) __attribute__((weak_import));
extern bool CGRequestListenEventAccess(void) __attribute__((weak_import));

static CFMachPortRef kp_tap;
static CFRunLoopSourceRef kp_source;
static CFRunLoopRef kp_run_loop;
static volatile bool kp_stopping;

static os_unfair_lock kp_state_lock = OS_UNFAIR_LOCK_INIT;
static bool kp_cached_ime = false;
static bool kp_cached_squirrel = false;
static char kp_cached_app[256] = "未知应用";
static bool kp_observers_installed = false;
static id kp_app_observer = nil;
static id kp_ime_observer = nil;

static void kp_refresh_ime_on_main(void) {
    @autoreleasepool {
        TISInputSourceRef source = TISCopyCurrentKeyboardInputSource();
        bool result = false;
        bool squirrel = false;
        if (source != NULL) {
            CFStringRef identifier = TISGetInputSourceProperty(source, kTISPropertyInputSourceID);
            CFStringRef localized = TISGetInputSourceProperty(source, kTISPropertyLocalizedName);
            char buffer[256] = {0};
            CFStringRef candidate = identifier != NULL ? identifier : localized;
            if (candidate != NULL && CFStringGetCString(candidate, buffer, sizeof(buffer), kCFStringEncodingUTF8)) {
                NSString *value = [NSString stringWithUTF8String:buffer];
                squirrel = [value localizedCaseInsensitiveContainsString:@"rime"] ||
                           [value localizedCaseInsensitiveContainsString:@"squirrel"];
                result = squirrel || [value localizedCaseInsensitiveContainsString:@"pinyin"] ||
                         [value localizedCaseInsensitiveContainsString:@"chinese"] ||
                         [value localizedCaseInsensitiveContainsString:@"拼音"] ||
                         [value localizedCaseInsensitiveContainsString:@"中文"];
            }
            if (!result && localized != NULL && CFStringGetCString(localized, buffer, sizeof(buffer), kCFStringEncodingUTF8)) {
                NSString *value = [NSString stringWithUTF8String:buffer];
                result = [value localizedCaseInsensitiveContainsString:@"拼音"] ||
                         [value localizedCaseInsensitiveContainsString:@"中文"] ||
                         [value localizedCaseInsensitiveContainsString:@"鼠须管"];
                squirrel = [value localizedCaseInsensitiveContainsString:@"鼠须管"];
            }
            CFRelease(source);
        }
        os_unfair_lock_lock(&kp_state_lock);
        kp_cached_ime = result;
        kp_cached_squirrel = squirrel;
        os_unfair_lock_unlock(&kp_state_lock);
    }
}

static void kp_refresh_app_on_main(NSRunningApplication *application) {
    @autoreleasepool {
        if (application == nil) {
            application = [[NSWorkspace sharedWorkspace] frontmostApplication];
        }
        NSString *name = application.localizedName ?: application.bundleIdentifier ?: @"未知应用";
        const char *utf8 = name.UTF8String ?: "未知应用";
        os_unfair_lock_lock(&kp_state_lock);
        strlcpy(kp_cached_app, utf8, sizeof(kp_cached_app));
        os_unfair_lock_unlock(&kp_state_lock);
    }
}

static void kp_install_main_observers(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (kp_observers_installed) {
            return;
        }
        kp_observers_installed = true;
        kp_refresh_ime_on_main();
        kp_refresh_app_on_main(nil);

        kp_app_observer = [[[NSWorkspace sharedWorkspace] notificationCenter]
            addObserverForName:NSWorkspaceDidActivateApplicationNotification
                        object:nil
                         queue:[NSOperationQueue mainQueue]
                    usingBlock:^(NSNotification *note) {
                        NSRunningApplication *app = note.userInfo[NSWorkspaceApplicationKey];
                        kp_refresh_app_on_main(app);
                    }];

        kp_ime_observer = [[NSDistributedNotificationCenter defaultCenter]
            addObserverForName:(NSString *)kTISNotifySelectedKeyboardInputSourceChanged
                        object:nil
                         queue:[NSOperationQueue mainQueue]
                    usingBlock:^(__unused NSNotification *note) {
                        kp_refresh_ime_on_main();
                    }];
    });
}

static bool kp_is_cjk_scalar(uint32_t scalar) {
    return (scalar >= 0x3400 && scalar <= 0x4DBF) ||
           (scalar >= 0x4E00 && scalar <= 0x9FFF) ||
           (scalar >= 0xF900 && scalar <= 0xFAFF) ||
           (scalar >= 0x20000 && scalar <= 0x2FA1F);
}

static const char *kp_key_name(CGKeyCode code) {
    static const char *names[128] = {
        [0]="A", [1]="S", [2]="D", [3]="F", [4]="H", [5]="G", [6]="Z", [7]="X",
        [8]="C", [9]="V", [11]="B", [12]="Q", [13]="W", [14]="E", [15]="R", [16]="Y",
        [17]="T", [18]="1", [19]="2", [20]="3", [21]="4", [22]="6", [23]="5", [24]="=",
        [25]="9", [26]="7", [27]="-", [28]="8", [29]="0", [30]="]", [31]="O", [32]="U",
        [33]="[", [34]="I", [35]="P", [37]="L", [38]="J", [39]="'", [40]="K", [41]=";",
        [42]="\\", [43]=",", [44]="/", [45]="N", [46]="M", [47]=".", [49]=" ", [36]="回车",
        [48]="Tab", [51]="删除", [53]="Esc", [115]="Home", [119]="End", [123]="左", [124]="右",
        [125]="下", [126]="上"
    };
    if (code < 128 && names[code] != NULL) return names[code];
    return "未知键";
}

static bool kp_is_ime(void) {
    os_unfair_lock_lock(&kp_state_lock);
    bool value = kp_cached_ime;
    os_unfair_lock_unlock(&kp_state_lock);
    return value;
}

static bool kp_is_squirrel(void) {
    os_unfair_lock_lock(&kp_state_lock);
    bool value = kp_cached_squirrel;
    os_unfair_lock_unlock(&kp_state_lock);
    return value;
}

void kp_copy_frontmost_app(char *buffer, size_t size) {
    os_unfair_lock_lock(&kp_state_lock);
    strlcpy(buffer, kp_cached_app, size);
    os_unfair_lock_unlock(&kp_state_lock);
}

static CGEventRef kp_event_callback(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *refcon) {
    @autoreleasepool {
        (void)proxy;
        (void)refcon;
        if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
            if (kp_tap != NULL) CGEventTapEnable(kp_tap, true);
            return event;
        }
        if (type != kCGEventKeyDown || kp_stopping || IsSecureEventInputEnabled()) return event;

        CGEventFlags flags = CGEventGetFlags(event);
        CGKeyCode keycode = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
        const char *key = kp_key_name(keycode);
        bool ime = kp_is_ime();
        bool squirrel = kp_is_squirrel();
        UniChar characters[64] = {0};
        UniCharCount length = 64;
        CGEventKeyboardGetUnicodeString(event, length, &length, characters);
        int char_class = 6;
        int direct_cjk_count = 0;
        bool printable = false;
        for (UniCharCount index = 0; index < length; index++) {
            uint32_t scalar = characters[index];
            if (characters[index] >= 0xD800 && characters[index] <= 0xDBFF && index + 1 < length &&
                characters[index + 1] >= 0xDC00 && characters[index + 1] <= 0xDFFF) {
                UniChar high = characters[index];
                UniChar low = characters[index + 1];
                scalar = 0x10000 + (((uint32_t)high - 0xD800) << 10) +
                         ((uint32_t)low - 0xDC00);
                index++;
            }
            if (scalar >= 'A' && scalar <= 'Z') { char_class = 1; printable = true; }
            else if (scalar >= 'a' && scalar <= 'z') { char_class = 1; printable = true; }
            else if (scalar >= '0' && scalar <= '9') { char_class = 2; printable = true; }
            else if (scalar == '\'' || scalar == '-') { char_class = 3; printable = true; }
            else if (scalar == ' ' || scalar == '\t' || scalar == '\n' || scalar == '\r' || scalar < 0x20) char_class = 4;
            else if (kp_is_cjk_scalar(scalar)) { direct_cjk_count++; char_class = 6; printable = true; }
            else { char_class = 4; printable = true; }
        }
        if (keycode == 51) char_class = 5;
        if (length == 0 && (keycode == 36 || keycode == 48 || keycode == 49 || keycode == 123 || keycode == 124 || keycode == 125 || keycode == 126)) char_class = 4;
        char app[256];
        kp_copy_frontmost_app(app, sizeof(app));
        kpGoEvent(keycode, flags, 1, 0, ime ? 1 : 0, squirrel ? 1 : 0, printable ? 1 : 0, direct_cjk_count, char_class, direct_cjk_count, (char *)key, app);
        return event;
    }
}

static bool kp_install_tap(void) {
    @autoreleasepool {
        if (kp_tap != NULL) return true;
        CGEventMask mask = CGEventMaskBit(kCGEventKeyDown);
        kp_tap = CGEventTapCreate(kCGHIDEventTap, kCGHeadInsertEventTap,
                                  kCGEventTapOptionListenOnly, mask,
                                  kp_event_callback, NULL);
        if (kp_tap == NULL) return false;
        kp_source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, kp_tap, 0);
        kp_run_loop = CFRunLoopGetCurrent();
        CFRunLoopAddSource(kp_run_loop, kp_source, kCFRunLoopCommonModes);
        CGEventTapEnable(kp_tap, true);
        kpGoPermission(0);
        return true;
    }
}

void kp_collector_run(void) {
    @autoreleasepool {
        kp_stopping = false;
        kp_install_main_observers();
        if (!kp_preflight_listen_event_access()) {
            kpGoPermission(1);
            kp_request_listen_event_access();
        }
        while (!kp_stopping) {
            @autoreleasepool {
                        if (!kp_install_tap()) {
                    kpGoPermission(1);
                    [NSThread sleepForTimeInterval:2.0];
                    continue;
                }
                CFRunLoopRun();
            }
        }
    }
}

void kp_collector_stop(void) {
    kp_stopping = true;
    if (kp_run_loop != NULL) CFRunLoopStop(kp_run_loop);
    if (kp_source != NULL) {
        CFRunLoopRemoveSource(kp_run_loop, kp_source, kCFRunLoopCommonModes);
        CFRelease(kp_source);
        kp_source = NULL;
    }
    if (kp_tap != NULL) {
        CGEventTapEnable(kp_tap, false);
        CFRelease(kp_tap);
        kp_tap = NULL;
    }
}

bool kp_is_secure_event_input_enabled(void) { return IsSecureEventInputEnabled(); }

bool kp_preflight_listen_event_access(void) {
    return CGPreflightListenEventAccess == NULL || CGPreflightListenEventAccess();
}

void kp_request_listen_event_access(void) {
    if (CGRequestListenEventAccess != NULL) {
        CGRequestListenEventAccess();
    }
}

void kp_open_input_monitoring_settings(void) {
    @autoreleasepool {
        kp_request_listen_event_access();
        NSURL *url = [NSURL URLWithString:@"x-apple.systempreferences:com.apple.preference.security?Privacy_ListenEvent"];
        [[NSWorkspace sharedWorkspace] openURL:url];
    }
}
