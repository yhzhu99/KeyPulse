#import "collector_darwin.h"
#import <AppKit/AppKit.h>
#import <Carbon/Carbon.h>
#import <CoreGraphics/CoreGraphics.h>
#import <IOKit/hidsystem/IOLLEvent.h>
#import <Foundation/Foundation.h>
#import <os/lock.h>
#import <string.h>

extern bool CGPreflightListenEventAccess(void) __attribute__((weak_import));
extern bool CGRequestListenEventAccess(void) __attribute__((weak_import));

static CFMachPortRef kp_tap;
static CFRunLoopSourceRef kp_source;
static CFRunLoopTimerRef kp_perm_timer;
static CFRunLoopRef kp_run_loop;
static volatile bool kp_stopping;
static uint64_t kp_previous_modifier_flags = 0;

static os_unfair_lock kp_state_lock = OS_UNFAIR_LOCK_INIT;
static bool kp_cached_ime = false;
static bool kp_cached_squirrel = false;
static char kp_cached_app[256] = "";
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

static NSString *kp_resolve_app_name(NSRunningApplication *application) {
    if (application == nil) {
        return nil;
    }
    NSCharacterSet *whitespace = [NSCharacterSet whitespaceAndNewlineCharacterSet];
    NSString *localized = [application.localizedName stringByTrimmingCharactersInSet:whitespace];
    if (localized.length > 0) {
        return localized;
    }
    NSString *bundleFile = [[application.bundleURL lastPathComponent] stringByDeletingPathExtension];
    bundleFile = [bundleFile stringByTrimmingCharactersInSet:whitespace];
    if (bundleFile.length > 0) {
        return bundleFile;
    }
    NSString *execName = [[application.executableURL lastPathComponent] stringByTrimmingCharactersInSet:whitespace];
    if (execName.length > 0) {
        return execName;
    }
    NSString *bundleID = [application.bundleIdentifier stringByTrimmingCharactersInSet:whitespace];
    if (bundleID.length > 0) {
        NSArray<NSString *> *parts = [bundleID componentsSeparatedByString:@"."];
        NSString *last = [parts.lastObject stringByTrimmingCharactersInSet:whitespace];
        return last.length > 0 ? last : bundleID;
    }
    return nil;
}

static void kp_refresh_app_on_main(NSRunningApplication *application) {
    @autoreleasepool {
        if (application == nil) {
            application = [[NSWorkspace sharedWorkspace] frontmostApplication];
        }
        NSString *name = kp_resolve_app_name(application);
        if (name.length == 0) {
            return;
        }
        const char *utf8 = name.UTF8String;
        if (utf8 == NULL || utf8[0] == '\0') {
            return;
        }
        os_unfair_lock_lock(&kp_state_lock);
        strlcpy(kp_cached_app, utf8, sizeof(kp_cached_app));
        os_unfair_lock_unlock(&kp_state_lock);
    }
}

void kp_warmup_frontmost_state(void) {
    @autoreleasepool {
        kp_refresh_app_on_main(nil);
        if ([NSThread isMainThread]) {
            kp_refresh_ime_on_main();
        }
    }
}

static void kp_install_main_observers(void) {
    void (^install)(void) = ^{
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
                        kp_refresh_ime_on_main();
                    }];

        kp_ime_observer = [[NSDistributedNotificationCenter defaultCenter]
            addObserverForName:(NSString *)kTISNotifySelectedKeyboardInputSourceChanged
                        object:nil
                         queue:[NSOperationQueue mainQueue]
                    usingBlock:^(__unused NSNotification *note) {
                        kp_refresh_ime_on_main();
                    }];
    };
    if ([NSThread isMainThread]) {
        install();
    } else {
        dispatch_async(dispatch_get_main_queue(), install);
    }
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
        [48]="Tab", [51]="删除", [53]="Esc", [64]="F17", [65]="小键盘.", [67]="小键盘*",
        [69]="小键盘+", [71]="小键盘清除", [75]="小键盘/", [76]="小键盘回车", [78]="小键盘-",
        [79]="F18", [80]="F19", [81]="小键盘=", [82]="小键盘0", [83]="小键盘1", [84]="小键盘2",
        [85]="小键盘3", [86]="小键盘4", [87]="小键盘5", [88]="小键盘6", [89]="小键盘7",
        [90]="F20", [91]="小键盘8", [92]="小键盘9", [96]="F5", [97]="F6", [98]="F7",
        [99]="F3", [100]="F8", [101]="F9", [103]="F11", [105]="F13", [106]="F16",
        [107]="F14", [109]="F10", [111]="F12", [113]="F15", [114]="帮助", [115]="Home",
        [116]="上页", [117]="前向删除", [118]="F4", [119]="End", [120]="F2", [121]="下页",
        [122]="F1", [123]="左", [124]="右", [125]="下", [126]="上"
    };
    if (code < 128 && names[code] != NULL) return names[code];
    return "未知键";
}

static const uint64_t kp_hardware_modifier_mask =
    NX_DEVICELSHIFTKEYMASK | NX_DEVICERSHIFTKEYMASK |
    NX_DEVICELCMDKEYMASK | NX_DEVICERCMDKEYMASK |
    NX_DEVICELCTLKEYMASK | NX_DEVICERCTLKEYMASK |
    NX_DEVICELALTKEYMASK | NX_DEVICERALTKEYMASK |
    kCGEventFlagMaskAlphaShift | kCGEventFlagMaskSecondaryFn;

static const uint64_t kp_generic_modifier_mask =
    NX_SHIFTMASK | NX_CONTROLMASK | NX_ALTERNATEMASK |
    NX_COMMANDMASK | NX_ALPHASHIFTMASK | NX_SECONDARYFNMASK;

bool kp_modifier_press_edge(uint64_t previous_flags, uint64_t current_flags) {
    // Caps Lock is a toggle key: each state switch is one physical press.
    if (((previous_flags ^ current_flags) & kCGEventFlagMaskAlphaShift) != 0) {
        return true;
    }
    uint64_t previous_hw = previous_flags & kp_hardware_modifier_mask;
    uint64_t current_hw = current_flags & kp_hardware_modifier_mask;
    if ((current_hw & ~previous_hw) != 0) {
        return true;
    }
    uint64_t previous_generic = previous_flags & kp_generic_modifier_mask;
    uint64_t current_generic = current_flags & kp_generic_modifier_mask;
    return (current_generic & ~previous_generic) != 0;
}

bool kp_media_key_is_press(int64_t subtype, int64_t data1) {
    if (subtype != NX_SUBTYPE_AUX_CONTROL_BUTTONS) {
        return false;
    }
    int key_state = (int)((data1 & 0xFF00) >> 8);
    bool is_repeat = (data1 & 0x1) != 0;
    return key_state == 0x0A && !is_repeat;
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
    if (buffer == NULL || size == 0) {
        return;
    }
    os_unfair_lock_lock(&kp_state_lock);
    bool empty = (kp_cached_app[0] == '\0');
    if (!empty) {
        strlcpy(buffer, kp_cached_app, size);
    }
    os_unfair_lock_unlock(&kp_state_lock);
    if (!empty) {
        return;
    }
    kp_refresh_app_on_main(nil);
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
        if (kp_stopping) return event;

        if (type == kCGEventFlagsChanged) {
            uint64_t current = (uint64_t)CGEventGetFlags(event);
            uint64_t previous = kp_previous_modifier_flags;
            kp_previous_modifier_flags = current;
            if (IsSecureEventInputEnabled()) return event;
            if (kp_modifier_press_edge(previous, current)) {
                char app[256];
                kp_copy_frontmost_app(app, sizeof(app));
                kpGoEvent(0, current, KP_EVENT_MODIFIER, 0, 0, 0, 0, 0, 0, 0, 0, (char *)"修饰键", app);
            }
            return event;
        }
        if (type == NX_SYSDEFINED) {
            if (IsSecureEventInputEnabled()) return event;
            NSEvent *nsEvent = [NSEvent eventWithCGEvent:event];
            if (nsEvent != nil &&
                kp_media_key_is_press((int64_t)nsEvent.subtype, (int64_t)nsEvent.data1)) {
                char app[256];
                kp_copy_frontmost_app(app, sizeof(app));
                kpGoEvent(0, 0, KP_EVENT_MEDIA, 0, 0, 0, 0, 0, 0, 0, 0, (char *)"媒体键", app);
            }
            return event;
        }
        if (type != kCGEventKeyDown || IsSecureEventInputEnabled()) return event;

        CGEventFlags flags = CGEventGetFlags(event);
        CGKeyCode keycode = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
        bool repeat = CGEventGetIntegerValueField(event, kCGKeyboardEventAutorepeat) != 0;
        if (repeat) {
            if (keycode == 51) {
                char app[256];
                kp_copy_frontmost_app(app, sizeof(app));
                kpGoEvent(keycode, flags, KP_EVENT_KEY_DOWN, 1, 0,
                          kp_is_ime() ? 1 : 0, kp_is_squirrel() ? 1 : 0,
                          0, 0, 5, 0, (char *)"删除", app);
            }
            return event;
        }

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
        kpGoEvent(keycode, flags, KP_EVENT_KEY_DOWN, 0, 0, ime ? 1 : 0, squirrel ? 1 : 0,
                  printable ? 1 : 0, direct_cjk_count, char_class, direct_cjk_count,
                  (char *)key, app);
        return event;
    }
}

static void kp_teardown_tap(void) {
    if (kp_perm_timer != NULL) {
        CFRunLoopTimerInvalidate(kp_perm_timer);
        CFRelease(kp_perm_timer);
        kp_perm_timer = NULL;
    }
    if (kp_source != NULL && kp_run_loop != NULL) {
        CFRunLoopRemoveSource(kp_run_loop, kp_source, kCFRunLoopCommonModes);
    }
    if (kp_source != NULL) {
        CFRelease(kp_source);
        kp_source = NULL;
    }
    if (kp_tap != NULL) {
        CGEventTapEnable(kp_tap, false);
        CFRelease(kp_tap);
        kp_tap = NULL;
    }
}

static void kp_perm_timer_callback(CFRunLoopTimerRef timer, void *info) {
    (void)timer;
    (void)info;
    if (kp_stopping) return;
    if (!kp_preflight_listen_event_access()) {
        kpGoPermission(1);
        if (kp_run_loop != NULL) CFRunLoopStop(kp_run_loop);
    }
}

static bool kp_install_tap(void) {
    @autoreleasepool {
        if (!kp_preflight_listen_event_access()) {
            return false;
        }
        if (kp_tap != NULL) return true;
        CGEventMask mask = CGEventMaskBit(kCGEventKeyDown) |
                           CGEventMaskBit(kCGEventFlagsChanged) |
                           CGEventMaskBit(NX_SYSDEFINED);
        kp_tap = CGEventTapCreate(kCGHIDEventTap, kCGHeadInsertEventTap,
                                  kCGEventTapOptionListenOnly, mask,
                                  kp_event_callback, NULL);
        if (kp_tap == NULL) return false;
        kp_previous_modifier_flags = (uint64_t)CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);
        kp_source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, kp_tap, 0);
        kp_run_loop = CFRunLoopGetCurrent();
        CFRunLoopAddSource(kp_run_loop, kp_source, kCFRunLoopCommonModes);
        kp_perm_timer = CFRunLoopTimerCreate(kCFAllocatorDefault,
                                             CFAbsoluteTimeGetCurrent() + 5.0,
                                             5.0, 0, 0,
                                             kp_perm_timer_callback, NULL);
        if (kp_perm_timer != NULL) {
            CFRunLoopAddTimer(kp_run_loop, kp_perm_timer, kCFRunLoopCommonModes);
        }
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
                if (!kp_preflight_listen_event_access() || !kp_install_tap()) {
                    kpGoPermission(1);
                    [NSThread sleepForTimeInterval:2.0];
                    continue;
                }
                CFRunLoopRun();
                kp_teardown_tap();
            }
        }
        kp_run_loop = NULL;
    }
}

void kp_collector_stop(void) {
    kp_stopping = true;
    if (kp_run_loop != NULL) CFRunLoopStop(kp_run_loop);
    kp_teardown_tap();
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
