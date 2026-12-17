#ifndef KEYPULSE_COLLECTOR_DARWIN_H
#define KEYPULSE_COLLECTOR_DARWIN_H

#include <stdbool.h>
#include <stdint.h>
#include <stddef.h>

extern void kpGoEvent(uint16_t keycode, uint64_t flags, int key_down,
                      int secure, int ime, int squirrel_rime, int printable, int unicode_count,
                      int char_class, int direct_cjk_count,
                      char *key_name, char *app_name);
extern void kpGoPermission(int required);

void kp_collector_run(void);
void kp_collector_stop(void);
void kp_open_input_monitoring_settings(void);
bool kp_is_secure_event_input_enabled(void);
bool kp_preflight_listen_event_access(void);
void kp_request_listen_event_access(void);
void kp_copy_frontmost_app(char *buffer, size_t size);

#endif
