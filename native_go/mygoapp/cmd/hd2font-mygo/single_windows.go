//go:build windows && amd64 && singleexe

package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"

	"hd2font/native/mygoapp"
	"hd2font/native/mygoapp/production"
)

//go:embed NOTICES.txt
var notices embed.FS

func main() {
	var o mygoapp.Options
	o.SessionOnly = true
	flag.StringVar(&o.Locale, "locale", "", "interface language")
	flag.StringVar(&o.InitialFont, "font", "", "initial font file")
	flag.IntVar(&o.Width, "width", 1140, "window width")
	flag.IntVar(&o.Height, "height", 860, "window height")
	licenses := flag.Bool("licenses", false, "print embedded third-party notices and exit")
	game := flag.String("game", "", "read game assets from this folder when exporting without the UI")
	out := flag.String("output", "", "export to this new ZIP (default with --font and --game: beside the executable)")
	langs := flag.String("languages", "sc", "comma-separated language groups")
	outlines := flag.Bool("outlines", true, "process outlines when exporting")
	weights := flag.Bool("match-weights", true, "fit the original slot weights when exporting")
	name := flag.String("name", "HD2 Custom Fonts", "mod name when exporting")
	latinChinese := flag.Bool("latin-chinese", false, "append Chinese UI characters under the Latin atlases when exporting")
	flag.Parse()
	if *licenses {
		text, e := notices.ReadFile("NOTICES.txt")
		if e != nil {
			os.Exit(1)
		}
		_, e = os.Stdout.Write(text)
		if e != nil {
			os.Exit(1)
		}
		return
	}
	p, e := os.Executable()
	if e == nil {
		var b *production.Backend
		b, e = production.NewSession(filepath.Dir(p))
		if e == nil {
			if *out != "" || *game != "" && o.InitialFont != "" {
				ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
				var info mygoapp.FontInfo
				if *out == "" {
					*out, e = mygoapp.NextOutputZIP(filepath.Dir(p))
				}
				if e == nil {
					info, e = b.InspectFont(ctx, o.InitialFont)
				}
				if e == nil {
					groups := strings.Split(*langs, ",")
					for i := range groups {
						groups[i] = strings.TrimSpace(groups[i])
					}
					sort.Strings(groups)
					_, e = b.Generate(ctx, mygoapp.BuildRequest{GameFolder: *game, Font: mygoapp.FontSelection{Path: info.Path}, Languages: groups, MatchWeights: *weights, ProcessOutlines: *outlines, StripEmptyGlyphs: true, LatinChinese: *latinChinese, ModName: *name, OutputZIP: *out}, nil)
				}
				cancel()
			} else {
				o.Backend = b
				e = mygoapp.Run(o)
			}
			_ = b.Close()
		}
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
