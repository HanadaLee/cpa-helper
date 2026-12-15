package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const bocExchangeRateURL = "https://www.boc.cn/sourcedb/whpj/"

func fetchBOCExchangeRate(ctx context.Context) (exchangeRate, error) {
	return fetchBOCPage(ctx, httpClient(15*time.Second), bocExchangeRateURL)
}

func fetchBOCPage(ctx context.Context, client *http.Client, url string) (exchangeRate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return exchangeRate{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return exchangeRate{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return exchangeRate{}, fmt.Errorf("BOC HTTP status %d", resp.StatusCode)
	}
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return exchangeRate{}, err
	}
	if len(body) > limit {
		return exchangeRate{}, fmt.Errorf("BOC page exceeds %d bytes", limit)
	}
	rate, err := parseBOCExchangeRate(body)
	if err != nil {
		return exchangeRate{}, err
	}
	rate.FetchedAt = time.Now().In(appTimeLocation).Truncate(time.Second)
	return rate, nil
}

func parseBOCExchangeRate(body []byte) (exchangeRate, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return exchangeRate{}, err
	}
	for table := range doc.Descendants() {
		if table.Type != html.ElementNode || table.Data != "table" {
			continue
		}
		var header []string
		for row := range table.Descendants() {
			if row.Type != html.ElementNode || row.Data != "tr" {
				continue
			}
			cells := bocRowCells(row)
			if slices.Contains(cells, "货币名称") && slices.Contains(cells, "中行折算价") && slices.Contains(cells, "发布日期") {
				header = cells
				continue
			}
			if len(header) == 0 || len(cells) != len(header) || cells[slices.Index(header, "货币名称")] != "美元" {
				continue
			}
			price := cells[slices.Index(header, "中行折算价")]
			date := cells[slices.Index(header, "发布日期")]
			// The raw page puts a full timestamp in the date cell; its script
			// strips the time, which is also shown in the following column.
			if i := slices.Index(header, "发布时间"); i >= 0 && !strings.Contains(date, ":") {
				date += " " + cells[i]
			}
			return parseBOCQuote(price, date)
		}
	}
	return exchangeRate{}, fmt.Errorf("BOC USD conversion quote not found")
}

func bocRowCells(row *html.Node) []string {
	var cells []string
	for cell := range row.ChildNodes() {
		if cell.Type != html.ElementNode || (cell.Data != "td" && cell.Data != "th") {
			continue
		}
		var text strings.Builder
		for n := range cell.Descendants() {
			if n.Type == html.TextNode {
				text.WriteString(n.Data)
			}
		}
		cells = append(cells, strings.Join(strings.Fields(text.String()), " "))
	}
	return cells
}

var bocPrice = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func parseBOCQuote(price, date string) (exchangeRate, error) {
	if !bocPrice.MatchString(price) {
		return exchangeRate{}, fmt.Errorf("invalid BOC USD price")
	}
	// BOC quotes CNY per 100 USD. Scale the decimal before rounding to float64.
	usdCNY, err := strconv.ParseFloat(price+"e-2", 64)
	if err != nil || usdCNY <= 0 {
		return exchangeRate{}, fmt.Errorf("invalid BOC USD price")
	}
	date = strings.NewReplacer("/", "-", ".", "-").Replace(date)
	published, err := time.ParseInLocation("2006-01-02 15:04:05", date, appTimeLocation)
	if err != nil {
		return exchangeRate{}, fmt.Errorf("invalid BOC publication time: %w", err)
	}
	return exchangeRate{USDCNY: usdCNY, PublishedAt: published}, nil
}
