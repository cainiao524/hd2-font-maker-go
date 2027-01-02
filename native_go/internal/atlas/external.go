//go:build !singleexe

package atlas

import "context"

func generateSheet(ctx context.Context, sources []Source, opts Options) (*Result, error) {
	return generateExternal(ctx, sources, opts)
}
