#include "atlas.h"
#include <msdf-atlas-gen/msdf-atlas-gen.h>
#include <memory>
#include <atomic>
#include <cstring>
#include <cstdio>
#include <limits>
#include <exception>
using namespace msdf_atlas;
namespace {
struct State {
    std::unique_ptr<msdfgen::FreetypeHandle,decltype(&msdfgen::deinitializeFreetype)> ft{msdfgen::initializeFreetype(),msdfgen::deinitializeFreetype};
    std::vector<GlyphGeometry> shapes;
    std::vector<FontGeometry> fonts;
    std::vector<hd_glyph> glyphs;
    std::vector<hd_kern> kerns;
    std::vector<unsigned char> pixels;
    std::atomic<bool> cancelled{false};
};
int fail(char* out,const char* text){std::snprintf(out,256,"%s",text);return 1;}
}
void* hd_atlas_new(){try{auto s=std::make_unique<State>();return s->ft?s.release():nullptr;}catch(...){return nullptr;}}
void hd_atlas_delete(void* ptr){delete static_cast<State*>(ptr);}
void hd_atlas_cancel(void* ptr){static_cast<State*>(ptr)->cancelled=true;}
int hd_atlas_add(void* ptr,const unsigned char* data,int size,const int32_t* chars,int count,char* error){
    try{auto& s=*static_cast<State*>(ptr);Charset cs;for(int i=0;i<count;++i)cs.add(chars[i]);
    std::unique_ptr<msdfgen::FontHandle,decltype(&msdfgen::destroyFont)> font(msdfgen::loadFontData(s.ft.get(),data,size),msdfgen::destroyFont);
    if(!font)return fail(error,"FreeType cannot open the prepared font");s.fonts.emplace_back(&s.shapes);
    if(s.fonts.back().loadCharset(font.get(),1,cs,true,true)<0)return fail(error,"cannot load atlas glyph outlines");return 0;
    }catch(const std::exception& e){return fail(error,e.what());}catch(...){return fail(error,"could not prepare atlas outlines");}
}
int hd_atlas_render(void* ptr,int w,int h,int threads,hd_sheet* out,char* error){
 try{auto& s=*static_cast<State*>(ptr);TightAtlasPacker pack;
 if(w>0)pack.setDimensions(w,h);else pack.setDimensionsConstraint(DimensionsConstraint::POWER_OF_TWO_RECTANGLE);
 pack.setSpacing(0);pack.setScale(32);pack.setPixelRange(8);pack.setMiterLimit(1);pack.setOriginPixelAlignment(true,true);pack.setInnerPixelPadding(2);pack.setOuterPixelPadding(1);
 if(pack.pack(s.shapes.data(),int(s.shapes.size())))return fail(error,"Could not fit all glyphs into atlas");pack.getDimensions(w,h);
 if(w<=0||h<=0||w>16384||h>16384)return fail(error,"invalid atlas dimensions");
 for(auto& g:s.shapes){if(s.cancelled)return fail(error,"cancelled");g.edgeColoring(msdfgen::edgeColoringInkTrap,3,0);}
 GeneratorAttributes attr;attr.config.overlapSupport=false;attr.scanlinePass=false;
 ImmediateAtlasGenerator<float,4,mtsdfGenerator,BitmapAtlasStorage<byte,4>> generator(w,h);generator.setAttributes(attr);generator.setThreadCount(threads);
 for(size_t i=0;i<s.shapes.size();i+=256){if(s.cancelled)return fail(error,"cancelled");generator.generate(s.shapes.data()+i,int(std::min<size_t>(256,s.shapes.size()-i)));}
 auto bitmap=(msdfgen::BitmapConstSection<byte,4>)generator.atlasStorage();bitmap.reorient(msdfgen::Y_DOWNWARD);s.pixels.resize(size_t(w)*h*4);for(int y=0;y<h;++y)std::memcpy(s.pixels.data()+size_t(y)*w*4,bitmap(0,y),size_t(w)*4);
 s.glyphs.clear();s.kerns.clear();for(const auto& font:s.fonts){for(const auto& g:font.getGlyphs()){hd_glyph m{};m.code=g.getCodepoint();m.width=g.getAdvance();double l,b,r,t;
 g.getQuadPlaneBounds(l,b,r,t);if(l||b||r||t){m.plane[0]=l;m.plane[1]=-t;m.plane[2]=r;m.plane[3]=-b;}g.getQuadAtlasBounds(l,b,r,t);if(l||b||r||t){m.atlas[0]=l;m.atlas[1]=h-t;m.atlas[2]=r;m.atlas[3]=h-b;}s.glyphs.push_back(m);}
 for(const auto& p:font.getKerning()){auto a=font.getGlyph(msdfgen::GlyphIndex(p.first.first)),b=font.getGlyph(msdfgen::GlyphIndex(p.first.second));if(a&&b&&a->getCodepoint()&&b->getCodepoint()&&p.second)s.kerns.push_back({a->getCodepoint(),b->getCodepoint(),p.second});}}
 *out={s.pixels.data(),s.glyphs.data(),s.kerns.data(),w,h,int(s.glyphs.size()),int(s.kerns.size())};return 0;
 }catch(const std::exception& e){return fail(error,e.what());}catch(...){return fail(error,"could not generate atlas");}
}
