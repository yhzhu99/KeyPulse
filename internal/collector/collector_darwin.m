#import "collector_darwin.h"
#import <AppKit/AppKit.h>
#import <Carbon/Carbon.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>

static CFMachPortRef kp_tap;
static CFRunLoopSourceRef kp_source;
static CFRunLoopRef kp_run_loop;
static volatile bool kp_stopping;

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
    TISInputSourceRef source = TISCopyCurrentKeyboardInputSource();
    if (source == NULL) return false;
    CFStringRef identifier = TISGetInputSourceProperty(source, kTISPropertyInputSourceID);
    CFStringRef localized = TISGetInputSourceProperty(source, kTISPropertyLocalizedName);
    char buffer[256] = {0};
    bool result = false;
    CFStringRef candidate = identifier != NULL ? identifier : localized;
    if (candidate != NULL && CFStringGetCString(candidate, buffer, sizeof(buffer), kCFStringEncodingUTF8)) {
        NSString *value = [NSString stringWithUTF8String:buffer];
        result = [value localizedCaseInsensitiveContainsString:@"rime"] ||
                 [value localizedCaseInsensitiveContainsString:@"pinyin"] ||
                 [value localizedCaseInsensitiveContainsString:@"chinese"] ||
                 [value localizedCaseInsensitiveContainsString:@"拼音"] ||
                 [value localizedCaseInsensitiveContainsString:@"中文"];
    }
    if (!result && localized != NULL && CFStringGetCString(localized, buffer, sizeof(buffer), kCFStringEncodingUTF8)) {
        NSString *value = [NSString stringWithUTF8String:buffer];
        result = [value localizedCaseInsensitiveContainsString:@"拼音"] ||
                 [value localizedCaseInsensitiveContainsString:@"中文"];
    }
    CFRelease(source);
    return result;
}

static const char *kp_frontmost_app(void) {
    NSRunningApplication *application = [[NSWorkspace sharedWorkspace] frontmostApplication];
    NSString *name = application.localizedName ?: application.bundleIdentifier ?: @"未知应用";
    return strdup(name.UTF8String ?: "未知应用");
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
        bool printable = strlen(key) == 1 || strcmp(key, " ") == 0;
        int ime_estimate = 0;
        if (ime) {
            UniChar characters[64] = {0};
            UniCharCount length = 64;
            CGEventKeyboardGetUnicodeString(event, length, &length, characters);
            for (UniCharCount index = 0; index < length; index++) {
                UniChar character = characters[index];
                if (character != ' ' && character != '\t' && character != '\n' && character != '\r') ime_estimate++;
            }
            if (ime_estimate == 0 && ((key[0] >= '0' && key[0] <= '9') || strcmp(key, " ") == 0)) ime_estimate = 1;
        }
        const char *app = kp_frontmost_app();
        kpGoEvent(keycode, flags, 1, 0, ime ? 1 : 0, printable ? 1 : 0, ime_estimate, (char *)key, (char *)app);
        free((void *)app);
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

void kp_open_input_monitoring_settings(void) {
    NSURL *url = [NSURL URLWithString:@"x-apple.systempreferences:com.apple.preference.security?Privacy_ListenEvent"];
    [[NSWorkspace sharedWorkspace] openURL:url];
}
