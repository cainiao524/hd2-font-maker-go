#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { uint32_t code; double width, plane[4], atlas[4]; } hd_glyph;
typedef struct { uint32_t left,right; double advance; } hd_kern;
typedef struct { unsigned char *pixels; hd_glyph *glyphs; hd_kern *kerns; int w,h,ng,nk; } hd_sheet;
void *hd_atlas_new(void);
int hd_atlas_add(void*,const unsigned char*,int,const int32_t*,int,char*);
int hd_atlas_render(void*,int,int,int,hd_sheet*,char*);
void hd_atlas_cancel(void*);
void hd_atlas_delete(void*);
#ifdef __cplusplus
}
#endif
