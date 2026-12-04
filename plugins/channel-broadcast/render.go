package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"time"
	_ "time/tzdata"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// render.go draws public observation reports with embedded Chinese typography.
// The percentage column represents each group's complete host observation window;
// the adjacent strip represents its latest displayed time buckets. Separate
// annotations retain that distinction when a day contains more buckets than fit
// the image. Each row also shows its most recent observation timestamp, keeping a
// recently collected catalog distinguishable from recently observed service data.
//
// Color expresses published historical ratios rather than a claim about current
// routing eligibility. Unknown ratios remain gray even when other buckets have
// observations. A failed catalog refresh adds a prominent saved-data banner and
// retains the report's original collection timestamp. The same renderer produces
// administrator previews, offline exports, and Telegram attachments, so their
// labels and observation semantics stay identical.

const (
	// Table dimensions reserve separate horizontal regions for labels, percentages, and the bounded observation strip.
	imageWidth = 1200
	rowHeight  = 112
	tableTop   = 218
	chartLeft  = 648
	chartWidth = 504
)

var (
	// reportFont embeds the OFL-licensed font alongside its original distribution license in the installation package.
	//go:embed fonts/CommunityChartSans-Regular.otf
	reportFont []byte

	// The static picture uses the host's light surfaces and brand foreground, with semantic historical observation colors.
	ink     = color.RGBA{20, 20, 19, 255}
	muted   = color.RGBA{104, 104, 98, 255}
	paper   = color.RGBA{250, 249, 245, 255}
	stripe  = color.RGBA{243, 242, 237, 255}
	unknown = color.RGBA{220, 221, 216, 255}
	green   = color.RGBA{30, 137, 106, 255}
	lime    = color.RGBA{110, 143, 46, 255}
	amber   = color.RGBA{181, 125, 26, 255}
	red     = color.RGBA{190, 67, 55, 255}
)

// canvas owns one image and sized font faces for a single rendering operation.
type canvas struct {
	image *image.RGBA       // writable image pixel buffer
	faces map[int]font.Face // owned font sizes in pixels
}

// renderPNG creates a Chinese status table from the supplied observation report.
// The percentage and time-strip columns keep the host's full observation window
// distinct from the bounded buckets drawn in the chart. A missing ratio remains
// gray even when other buckets have values, while a recorded zero receives the
// lowest success-rate color. The caller supplies the presentation timezone and
// whether saved data needs a historical marker.
//
// Empty public catalogs render an explicit empty state. Group order, published
// proportions, observation timestamps, and bucket labels pass through without
// inference. Font setup and PNG encoding errors propagate to the caller, so the
// preview or sender never treats a partial image as a completed report.
func renderPNG(value report, title string, location *time.Location, stale bool) ([]byte, error) {
	parsed, err := opentype.Parse(reportFont)
	if err != nil {
		return nil, fmt.Errorf("parse report font: %w", err)
	}
	height := tableTop + max(1, len(value.Groups))*rowHeight + 134
	page := canvas{image: image.NewRGBA(image.Rect(0, 0, imageWidth, height)), faces: make(map[int]font.Face)}
	for _, size := range []int{14, 16, 18, 22, 28, 34} {
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return nil, fmt.Errorf("size report font: %w", err)
		}
		page.faces[size] = face
		defer face.Close()
	}
	page.fill(0, 0, imageWidth, height, paper)
	page.fill(0, 0, imageWidth, 7, ink)
	page.text(48, 64, 34, ink, boundedText(title, 40), 1080)
	page.text(48, 100, 18, muted, fmt.Sprintf("公开渠道状态 · 展示 %d / %d 个公开分组", len(value.Groups), value.TotalGroups), 1080)
	page.text(48, 133, 16, muted, "目录采集 "+value.CollectedAt.In(location).Format("2006-01-02 15:04:05 MST"), 1080)
	if stale {
		page.text(48, 167, 18, red, "历史数据 · 保留上次成功采集时间，请以最新实测为准", 1080)
	} else {
		page.text(48, 167, 16, muted, "历史观测仅供参考，实际可用性以请求结果为准。", 1080)
	}
	page.fill(32, 183, imageWidth-32, tableTop, ink)
	page.text(48, 207, 16, paper, "公开分组 / 最近实测", 330)
	page.text(406, 207, 16, paper, "窗口成功率", 220)
	page.text(chartLeft, 207, 16, paper, "近期历史 · 由旧到新", chartWidth)
	if len(value.Groups) == 0 {
		page.text(48, tableTop+65, 22, muted, "暂无公开分组", 1050)
	}
	for index, row := range value.Groups {
		top := tableTop + index*rowHeight
		if index%2 == 0 {
			page.fill(32, top, imageWidth-32, top+rowHeight, stripe)
		}
		page.text(48, top+38, 22, ink, row.Name, 330)
		page.text(48, top+69, 14, muted, "最近实测 "+observationTime(row.CheckedAt, location), 335)
		rateLabel := "暂无数据"
		if row.Rate != nil {
			rateLabel = fmt.Sprintf("%.1f%%", *row.Rate*100)
		}
		labelColor := ratioColor(row.Rate)
		if row.Rate == nil {
			labelColor = muted
		}
		page.text(406, top+40, 28, labelColor, rateLabel, 220)
		windowLabel := "观测窗口未提供"
		if row.WindowDays > 0 {
			windowLabel = fmt.Sprintf("窗口 %g 天", row.WindowDays)
		}
		page.text(406, top+70, 14, muted, windowLabel, 220)
		page.history(top, row)
	}
	footer := tableTop + max(1, len(value.Groups))*rowHeight
	legend := []struct {
		label string     // displayed observed-ratio range
		shade color.RGBA // matching chart semantic color
	}{
		{"≥ 99.5%", green},
		{"98% 至 99.5%", lime},
		{"90% 至 98%", amber},
		{"< 90%", red},
		{"缺测", unknown},
	}
	for index, item := range legend {
		left := 48 + index*223
		page.fill(left, footer+28, left+15, footer+43, item.shade)
		page.text(left+24, footer+42, 16, muted, item.label, 190)
	}
	page.text(48, footer+78, 14, muted, "百分比采用宿主公开观测值；色块最多展示最近 48 个时间桶，灰色表示缺少有效观测。", 1100)
	page.text(48, footer+105, 14, muted, "来源：本站公开模型目录 · 图片中的时间保留各自的数据含义", 1100)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, page.image); err != nil {
		return nil, fmt.Errorf("encode report PNG: %w", err)
	}
	return encoded.Bytes(), nil
}

// history draws one group's published time buckets in their original order.
// Short histories align to the right, and padding remains gray. Endpoint labels
// retain the host's bucket timezone representation instead of guessing calendar days.
func (page *canvas) history(top int, row groupRow) {
	for index := 0; index < maxBuckets; index++ {
		var rate *float64
		historyIndex := index - (maxBuckets - len(row.History))
		if historyIndex >= 0 {
			rate = row.History[historyIndex]
		}
		left := chartLeft + index*chartWidth/maxBuckets
		right := chartLeft + (index+1)*chartWidth/maxBuckets - 3
		page.fill(left, top+23, right, top+48, ratioColor(rate))
	}
	label := "暂无有效时间桶"
	if len(row.History) > 0 {
		label = fmt.Sprintf("%d 桶", len(row.History))
		if row.BucketMinutes > 0 {
			label += fmt.Sprintf(" · %d 分钟/桶", row.BucketMinutes)
		}
	}
	page.text(chartLeft, top+73, 14, muted, label, chartWidth)
	if row.FirstBucket != "" {
		page.text(chartLeft, top+96, 14, muted, row.FirstBucket+" 至 "+row.LastBucket, chartWidth)
	}
}

// ratioColor maps published proportions to the reference observation legend categories.
// A nil ratio always selects gray. Thresholds match the named legend intervals
// and describe historical observations independently from present group eligibility.
func ratioColor(rate *float64) color.RGBA {
	if rate == nil {
		return unknown
	}
	switch {
	case *rate >= 0.995:
		return green
	case *rate >= 0.98:
		return lime
	case *rate >= 0.90:
		return amber
	default:
		return red
	}
}

// observationTime formats a host observation timestamp in the configured image timezone.
// Missing or unparseable timestamps remain explicitly unknown. The function never
// substitutes collection time, because catalog retrieval does not constitute an observation.
func observationTime(value string, location *time.Location) string {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return "未提供"
	}
	return parsed.In(location).Format("01-02 15:04")
}

// fill paints one rectangular region with the requested opaque semantic color.
func (page *canvas) fill(left, top, right, bottom int, shade color.RGBA) {
	draw.Draw(page.image, image.Rect(left, top, right, bottom), &image.Uniform{C: shade}, image.Point{}, draw.Src)
}

// text draws one baseline-aligned label within its allocated horizontal width.
// Labels wider than their region end with an ellipsis at a complete rune
// boundary, preserving adjacent columns and preventing Chinese glyph clipping.
func (page *canvas) text(left, baseline, size int, shade color.RGBA, label string, width int) {
	drawer := font.Drawer{Dst: page.image, Src: &image.Uniform{C: shade}, Face: page.faces[size], Dot: fixed.P(left, baseline)}
	characters := []rune(strings.TrimSpace(label))
	if drawer.MeasureString(string(characters)).Ceil() > width {
		for len(characters) > 0 && drawer.MeasureString(string(characters)+"…").Ceil() > width {
			characters = characters[:len(characters)-1]
		}
		label = string(characters) + "…"
	}
	drawer.DrawString(label)
}
