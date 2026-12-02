//go:build windows && amd64

package production

import (
	"context"
	"encoding/binary"
	"maps"
	"slices"
	"strings"

	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/harfbuzz"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
	"hd2font/native/mygoapp"
)

func (b *Backend) preview(ctx context.Context, data []byte, req mygoapp.PreviewRequest) (mygoapp.PreviewResult, error) {
	if err := ctx.Err(); err != nil {
		return mygoapp.PreviewResult{}, err
	}
	target := req.Weight
	if target <= 0 {
		target = 400
		if req.MatchWeights {
			target = 700
		}
	}
	axes, err := fontcore.VariableAxes(data, req.Font.FaceIndex)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	faceIndex, emphasis := req.Font.FaceIndex, 0
	// fallbacks are the other family faces, nearest weight first, that fill
	// characters the chosen face lacks, as they do in the build.
	var fallbacks []mygoapp.FamilyFace
	coordinates := maps.Clone(req.Font.Axes)
	baseStyle, err := inventory.DescribeStyle(data, faceIndex)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	members := []mygoapp.FamilyFace{{Path: req.Font.Path, FaceIndex: faceIndex, Style: faceStyle(baseStyle)}}
	if len(req.Font.Family) > 0 && (req.AllFamily || req.SourceIndex > 0 || req.Font.AssignedSources() || (req.MatchWeights && len(axes) == 0)) {
		var indices []int
		req.Font, indices, err = b.uniqueFamily(ctx, data, req.Font)
		if err != nil {
			return mygoapp.PreviewResult{}, err
		}
		if indices != nil && req.SourceIndex > 0 && req.SourceIndex <= len(indices) {
			req.SourceIndex = indices[req.SourceIndex-1] + 1
		}
		members = append(members, req.Font.Family...)
	}
	weights := make([]uint16, len(members))
	for i, member := range members {
		weights[i] = uint16(member.Style.Weight)
	}
	index, emphasis, _, asDrawn := inventory.ResolveSlotWeight(weights, req.Font.WeightFaces, target, req.Font.SingleFontWeight, req.MatchWeights, req.Font.RawWeights[inventory.WeightRow(target)], len(axes) > 0, req.SourceIndex-1, req.SourceRaw)
	for i, member := range members {
		if i != index {
			fallbacks = append(fallbacks, member)
		}
	}
	slices.SortStableFunc(fallbacks, func(x, y mygoapp.FamilyFace) int { return abs(x.Style.Weight-target) - abs(y.Style.Weight-target) })
	if index > 0 {
		face := members[index]
		data, err = b.readFont(ctx, face.Path)
		if err != nil {
			return mygoapp.PreviewResult{}, err
		}
		if err = b.verifyFont(face.Path, data); err != nil {
			return mygoapp.PreviewResult{}, err
		}
		faceIndex, coordinates = face.FaceIndex, nil
		axes, err = fontcore.VariableAxes(data, faceIndex)
		if err != nil {
			return mygoapp.PreviewResult{}, err
		}
	}
	for _, axis := range axes {
		if axis.Tag == "wght" && req.MatchWeights && !asDrawn {
			if coordinates == nil {
				coordinates = make(map[string]float32)
			}
			value, ok := coordinates["wght"]
			if !ok {
				value = axis.Default
			}
			coordinates["wght"] = inventory.WeightCoordinate(axis.Min, axis.Default, axis.Max, value, target, len(members) > 1)
			emphasis = 0
		}
	}
	raw, err := sfntio.Parse(data, faceIndex)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	pixelGrid := false
	if head := raw.Tables["head"]; len(head) >= 20 {
		pixelGrid = binary.BigEndian.Uint16(head[18:20]) < 1000
	}
	// Bound only the visual sample; Build receives the untouched full source.
	text := []rune(req.Text)
	if len(text) > 512 {
		text = text[:512]
	}
	req.Text = string(text)
	characters := []rune{'?'}
	for _, cp := range text {
		if cp != '\n' && cp != '\r' && cp != '\t' {
			characters = append(characters, cp)
		}
	}
	slices.Sort(characters)
	characters = slices.Compact(characters)
	hb, err := harfbuzz.Open(b.binDir)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	defer hb.Close()
	instanced, err := hb.Instance(data, uint32(faceIndex), coordinates)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return mygoapp.PreviewResult{}, err
	}
	metadata, err := inventory.InspectFace(instanced)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	matched := false
	for _, cp := range characters {
		if _, ok := metadata.Chars[cp]; ok {
			matched = true
			break
		}
	}
	// Keep a valid cmap when every sample character is missing. The retained
	// character is not added to the displayed text; missing-glyph reporting stays.
	if !matched {
		if available := metadata.Codepoints(); len(available) > 0 {
			characters = append(characters, available[0])
		}
	}
	processor, err := fontcore.NewProcessor(b.binDir, b.workers)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	defer processor.Close()
	subset, err := processor.Subset(ctx, instanced, characters)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	prepared, err := processor.Prepare(ctx, subset, 0, nil, req.ProcessOutlines)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	if emphasis > 0 {
		prepared, _, err = processor.Style(ctx, prepared, emphasis, pixelGrid, req.ProcessOutlines)
		if err != nil {
			return mygoapp.PreviewResult{}, err
		}
	}
	// The selected face wins where it has a glyph. Only prepare other faces
	// for missing sample characters; large collections often cover them already.
	remaining := slices.DeleteFunc(slices.Clone(characters), func(cp rune) bool { _, ok := metadata.Chars[cp]; return ok })
	if len(fallbacks) > 0 && len(remaining) > 0 {
		var parts [][]byte
		for _, face := range fallbacks {
			part, drawn, err := b.previewPart(ctx, hb, processor, face, remaining, req.ProcessOutlines)
			if err != nil {
				return mygoapp.PreviewResult{}, err
			}
			if part != nil {
				parts = append(parts, part)
				remaining = slices.DeleteFunc(remaining, func(cp rune) bool { return slices.Contains(drawn, cp) })
				if len(remaining) == 0 {
					break
				}
			}
		}
		if prepared, err = processor.Merge(ctx, prepared, parts); err != nil {
			return mygoapp.PreviewResult{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return mygoapp.PreviewResult{}, err
	}
	result, err := b.renderPreviewData(ctx, prepared, req)
	if err == nil {
		style := members[index].Style
		result.FaceName = strings.TrimSpace(style.Family + " " + style.Subfamily)
		if result.FaceName == "" {
			result.FaceName = metadata.Name
		}
	}
	return result, err
}

func (b *Backend) renderPreviewData(ctx context.Context, prepared []byte, req mygoapp.PreviewRequest) (mygoapp.PreviewResult, error) {
	return mygoapp.RenderPreparedPreview(ctx, prepared, req)
}

// previewPart prepares the sample characters of one family face for merging,
// or returns nil when the face draws none of them.
func (b *Backend) previewPart(ctx context.Context, hb *harfbuzz.Engine, processor *fontcore.Processor, face mygoapp.FamilyFace, characters []rune, outlines bool) ([]byte, []rune, error) {
	data, err := b.readFont(ctx, face.Path)
	if err != nil {
		return nil, nil, err
	}
	if err := b.verifyFont(face.Path, data); err != nil {
		return nil, nil, err
	}
	instanced, err := hb.Instance(data, uint32(face.FaceIndex), nil)
	if err != nil {
		return nil, nil, err
	}
	metadata, err := inventory.InspectFace(instanced)
	if err != nil {
		return nil, nil, err
	}
	var drawn []rune
	for _, cp := range characters {
		if _, ok := metadata.Chars[cp]; ok {
			drawn = append(drawn, cp)
		}
	}
	if len(drawn) == 0 {
		return nil, nil, nil
	}
	subset, err := processor.Subset(ctx, instanced, drawn)
	if err != nil {
		return nil, nil, err
	}
	prepared, err := processor.Prepare(ctx, subset, 0, nil, outlines)
	return prepared, drawn, err
}

func abs(v int) int { return max(v, -v) }
