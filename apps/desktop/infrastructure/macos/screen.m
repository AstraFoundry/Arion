//go:build darwin

#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#include <string.h>
#include <unistd.h>
#include "context.h"
#include "_cgo_export.h"

extern AXError _AXUIElementGetWindow(AXUIElementRef element, CGWindowID *identifier);
int arion_secure_input(void);

static void copy_text(NSString *value, char *dest, size_t cap) {
    if (value.length) strlcpy(dest, value.UTF8String, cap);
}

int arion_screen_front(arion_screen_window *out) {
    memset(out, 0, sizeof(*out));
    @autoreleasepool {
        out->secure = arion_secure_input();
        NSRunningApplication *app = [NSWorkspace sharedWorkspace].frontmostApplication;
        if (!app) return ARION_SCREEN_NO_WINDOW;
        out->pid = app.processIdentifier;
        out->own = app.processIdentifier == getpid();
        copy_text(app.bundleIdentifier, out->bundle, sizeof(out->bundle));
        copy_text(app.localizedName, out->app_name, sizeof(out->app_name));
        out->known = out->bundle[0] != 0;
        if (!AXIsProcessTrusted()) return ARION_SCREEN_OK;
        AXUIElementRef application = AXUIElementCreateApplication(out->pid);
        if (!application) return ARION_SCREEN_OK;
        AXUIElementSetMessagingTimeout(application, 0.2f);
        CFTypeRef element = NULL;
        AXUIElementCopyAttributeValue(application, kAXFocusedUIElementAttribute, &element);
        if (element) {
            CFTypeRef subrole = NULL;
            if (AXUIElementCopyAttributeValue((AXUIElementRef)element, kAXSubroleAttribute, &subrole) == kAXErrorSuccess && subrole) {
                if (CFGetTypeID(subrole) == CFStringGetTypeID() && CFEqual(subrole, CFSTR("AXSecureTextField"))) out->secure = 1;
                CFRelease(subrole);
            }
            CFRelease(element);
        }
        CFTypeRef window = NULL;
        AXError copied = AXUIElementCopyAttributeValue(application, kAXFocusedWindowAttribute, &window);
        CFRelease(application);
        if (copied != kAXErrorSuccess || !window) return ARION_SCREEN_OK;
        CGWindowID identifier = 0;
        if (_AXUIElementGetWindow((AXUIElementRef)window, &identifier) == kAXErrorSuccess) out->window_id = identifier;
        CFRelease(window);
        return ARION_SCREEN_OK;
    }
}

static id screen_lock(void) {
    static id token;
    static dispatch_once_t once;
    dispatch_once(&once, ^{ token = [NSObject new]; });
    return token;
}

int arion_screen_capture(unsigned int window_id, void **image) {
    *image = NULL;
    if (window_id == 0) return ARION_SCREEN_NO_WINDOW;
    if (!CGPreflightScreenCaptureAccess()) return ARION_SCREEN_PERMISSION;
    @autoreleasepool {
        dispatch_semaphore_t listed = dispatch_semaphore_create(0);
        __block SCWindow *match = nil;
        __block int list_failed = 0;
        [SCShareableContent getShareableContentExcludingDesktopWindows:YES onScreenWindowsOnly:YES completionHandler:^(SCShareableContent *content, NSError *error) {
            for (SCWindow *window in content.windows) {
                if (window.windowID == window_id) { match = window; break; }
            }
            list_failed = content == nil && error != nil;
            dispatch_semaphore_signal(listed);
        }];
        if (dispatch_semaphore_wait(listed, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC)) != 0) return ARION_SCREEN_FAILED;
        if (!match) return list_failed ? ARION_SCREEN_FAILED : ARION_SCREEN_NO_WINDOW;
        SCContentFilter *filter = [[SCContentFilter alloc] initWithDesktopIndependentWindow:match];
        SCStreamConfiguration *config = [SCStreamConfiguration new];
        CGFloat scale = filter.pointPixelScale > 1 ? filter.pointPixelScale : 1;
        config.width = (size_t)MAX(match.frame.size.width * scale, 1);
        config.height = (size_t)MAX(match.frame.size.height * scale, 1);
        config.showsCursor = NO;
        config.capturesAudio = NO;
        dispatch_semaphore_t captured = dispatch_semaphore_create(0);
        __block CGImageRef pixels = NULL;
        __block int retired = 0;
        [SCScreenshotManager captureImageWithFilter:filter configuration:config completionHandler:^(CGImageRef next, NSError *error) {
            @synchronized(screen_lock()) {
                if (!retired && next) pixels = CGImageRetain(next);
            }
            (void)error;
            dispatch_semaphore_signal(captured);
        }];
        if (dispatch_semaphore_wait(captured, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC)) != 0) {
            @synchronized(screen_lock()) {
                retired = 1;
                if (pixels) CGImageRelease(pixels);
                pixels = NULL;
            }
            return ARION_SCREEN_FAILED;
        }
        if (!pixels) return ARION_SCREEN_FAILED;
        *image = (void *)pixels;
        return ARION_SCREEN_OK;
    }
}

void arion_screen_release(void *image) {
    if (image) CGImageRelease((CGImageRef)image);
}

void arion_focus_watch(void) {
    static int started = 0;
    if (started) return;
    started = 1;
    [[NSWorkspace sharedWorkspace].notificationCenter addObserverForName:NSWorkspaceDidActivateApplicationNotification object:nil queue:nil usingBlock:^(__unused NSNotification *note) {
        arionFrontAppChanged();
    }];
}
