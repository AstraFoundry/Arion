#ifndef ARION_CONTEXT_H
#define ARION_CONTEXT_H

enum {
    ARION_CONTEXT_OK = 0,
    ARION_CONTEXT_UNSUPPORTED = 1, // visible accessibility text produced no lines
    ARION_CONTEXT_NO_PERMISSION = 2,
    ARION_CONTEXT_NO_WINDOW = 3,
    ARION_CONTEXT_FAILED = 4,
    ARION_CONTEXT_TIMEOUT = 5,
    ARION_CONTEXT_NODE_LIMIT = 6,
    ARION_CONTEXT_DEPTH_LIMIT = 7,
    ARION_CONTEXT_TEXT_LIMIT = 8,
    ARION_CONTEXT_INVALID_RANGE = 9,
    ARION_CONTEXT_WINDOW_FRAME = 10,
};

// Window traversal limits are shared by dictation and keyboard context.
enum {
    ARION_AX_MAX_NODES = 4096,
    ARION_AX_MAX_DEPTH = 64,
    ARION_AX_MAX_TEXT = 32768,
};

// Text recognition levels of Vision.
enum {
    ARION_OCR_ACCURATE = 0,
    ARION_OCR_FAST = 1,
};

int arion_screen_permission(void);
void arion_screen_request(void);

// arion_ocr_image recognizes the text of an encoded image (PNG/JPEG) in
// reading order. *out is malloc'd UTF-8 the caller frees.
int arion_ocr_image(const void *bytes, long length, int level, char **out, double *ms);

enum {
    ARION_SCREEN_OK = 0,
    ARION_SCREEN_NO_WINDOW = 1,
    ARION_SCREEN_PERMISSION = 2,
    ARION_SCREEN_FAILED = 3,
};

// arion_screen_window names the frontmost window. It carries no pixels.
typedef struct {
    unsigned int window_id;
    int pid;
    int secure;
    int own;
    int known;
    char bundle[256];
    char app_name[256];
} arion_screen_window;

// arion_screen_front resolves the focused window. It does not capture it.
int arion_screen_front(arion_screen_window *out);
// arion_screen_capture retains one CGImage of that window. The caller
// releases it with arion_screen_release. The image is never written.
int arion_screen_capture(unsigned int window_id, void **image);
void arion_screen_release(void *image);
// arion_screen_recognize reads a CGImage with correction off. *out is
// malloc'd UTF-8 the caller frees. The image stays with the caller.
int arion_screen_recognize(void *image, char **out, double *ms);
// arion_focus_watch reports later frontmost-app changes. It captures nothing.
void arion_focus_watch(void);

// Reads visible text from the captured element's window using Accessibility.
// No screenshots or OCR; returns no partial text on a limit or focus change.
int arion_accessibility_window(void *element, int pid, double timeout_seconds, char **out, double *ms);

// arion_cursor_context reads up to max characters before and after the
// focused element's selection. Strings are malloc'd UTF-8 the caller frees.
int arion_cursor_context(void *element, long max, char **before, char **after, char **selected);

#endif
