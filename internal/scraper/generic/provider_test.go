package generic

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseJSONPrices_SingleAndArrayPaths(t *testing.T) {
	fallback := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	singleBody := []byte(`{"chart":{"result":[{"meta":{"regularMarketPrice":245.75,"regularMarketTime":1777593600}}]}}`)
	spec, err := parseJSONSpec(`https://example.com/q|chart.result[0].meta.regularMarketPrice|chart.result[0].meta.regularMarketTime|USD`)
	require.NoError(t, err)
	prices, err := parseJSONPrices(singleBody, "ACME", spec, fallback)
	require.NoError(t, err)
	require.Len(t, prices, 1)
	assert.Equal(t, "245.75", prices[0].Value.String())
	assert.Equal(t, "USD", prices[0].QuoteCommodity)
	assert.Equal(t, "json-url", prices[0].Source)

	arrBody := []byte(`{"data":[{"date":"15-05-2026","nav":"102.35"},{"date":"16-05-2026","nav":"103.10"}]}`)
	arrSpec, err := parseJSONSpec(`{"url":"https://example.com/nav","value_path":"data[*].nav","date_path":"data[*].date","date_format":"02-01-2006","quote":"INR"}`)
	require.NoError(t, err)
	arrPrices, err := parseJSONPrices(arrBody, "MYFUND", arrSpec, fallback)
	require.NoError(t, err)
	require.Len(t, arrPrices, 2)
	assert.Equal(t, "102.35", arrPrices[0].Value.String())
	assert.Equal(t, "2026-05-15", arrPrices[0].Date.Format("2006-01-02"))
	assert.Equal(t, "103.1", arrPrices[1].Value.String())
}

func TestParseHTMLTablePrices_AndValidation(t *testing.T) {
	fallback := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	htmlBody := []byte(`
		<html><body>
			<table><tr><th>Ignore</th></tr></table>
			<table>
				<tr><th>Date</th><th>NAV</th></tr>
				<tr><td>2026-05-10</td><td>₹1,234.50</td></tr>
				<tr><td>2026-05-11</td><td>₹1,240.00</td></tr>
			</table>
		</body></html>
	`)

	spec, err := parseHTMLSpec(`https://example.com/nav.html|1|0|1|INR`)
	require.NoError(t, err)
	prices, err := parseHTMLTablePrices(htmlBody, "MYBOND", spec, fallback)
	require.NoError(t, err)
	require.Len(t, prices, 2)
	assert.Equal(t, "1234.5", prices[0].Value.String())
	assert.Equal(t, "2026-05-10", prices[0].Date.Format("2006-01-02"))
	assert.Equal(t, "html-table", prices[0].Source)

	_, err = parseJSONSpec(`file:///etc/passwd|price`)
	assert.Error(t, err)
}

func TestValidateHTTPURL_BlocksSSRFTargets(t *testing.T) {
	assert.Error(t, validateHTTPURL("http://127.0.0.1:8080/secret"))
	assert.Error(t, validateHTTPURL("http://[::1]/secret"))
	assert.Error(t, validateHTTPURL("http://localhost:7500/api/config"))
	assert.Error(t, validateHTTPURL("http://169.254.169.254/latest/meta-data/"))
	assert.Error(t, validateHTTPURL("http://10.0.0.5/internal"))
	assert.Error(t, validateHTTPURL("http://192.168.1.1/admin"))
	assert.NoError(t, validateHTTPURL("https://example.com/prices.json"))
}
