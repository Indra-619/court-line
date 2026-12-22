package handlers

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
	"github.com/Indra-619/court-line/backend/pkg/pricing"
)

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// readAll collects every page of a list endpoint's repository call.
func readAll[T any](fetch func(repository.Page) ([]T, error)) ([]T, error) {
	var all []T
	for offset := 0; ; offset += maxListLimit {
		page, err := fetch(repository.Page{Limit: maxListLimit, Offset: offset})
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < maxListLimit {
			return all, nil
		}
	}
}

// ExportReport streams an Excel workbook with a per-court summary and the
// booking list, optionally limited to booking dates within from..to.
// GET /api/admin/reports/bookings.xlsx?from=YYYY-MM-DD&to=YYYY-MM-DD
func (h *BookingHandler) ExportReport(c *gin.Context) {
	from, to := c.Query("from"), c.Query("to")
	for _, d := range []string{from, to} {
		if d == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "from and to must be YYYY-MM-DD"})
			return
		}
	}
	if from != "" && to != "" && from > to {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from must not be after to"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	all, err := readAll(func(p repository.Page) ([]*entity.Booking, error) { return h.bookings.FindAll(ctx, p) })
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to build report"})
		return
	}
	courts, err := readAll(func(p repository.Page) ([]*entity.Court, error) { return h.courts.FindAll(ctx, p) })
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to build report"})
		return
	}

	bookings := make([]*entity.Booking, 0, len(all))
	for _, b := range all {
		if (from == "" || b.Date >= from) && (to == "" || b.Date <= to) {
			bookings = append(bookings, b)
		}
	}
	sort.Slice(bookings, func(i, j int) bool {
		if bookings[i].Date != bookings[j].Date {
			return bookings[i].Date < bookings[j].Date
		}
		return bookings[i].StartTime < bookings[j].StartTime
	})

	file, err := buildReport(bookings, courts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to build report"})
		return
	}
	defer file.Close()
	buf, err := file.WriteToBuffer()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to build report"})
		return
	}

	auditAdmin(c, "report.export", from+".."+to)
	c.Header("Content-Disposition", `attachment; filename="courtline-report.xlsx"`)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, xlsxContentType, buf.Bytes())
}

// buildReport writes text cells as strings, so a customer name starting
// with "=" stays text instead of becoming a formula.
func buildReport(bookings []*entity.Booking, courts []*entity.Court) (*excelize.File, error) {
	type total struct {
		name         string
		count        int
		hours, value float64
	}
	totals := map[string]*total{}
	for _, court := range courts {
		totals[court.ID] = &total{name: court.Name}
	}

	rows := [][]any{{"Date", "Start", "End", "Court", "Customer", "Phone", "Price (Rp)", "Status"}}
	for _, b := range bookings {
		t := totals[b.CourtID]
		if t == nil {
			t = &total{name: "Deleted court"}
			totals[b.CourtID] = t
		}
		if b.Status != entity.BookingStatusCancelled {
			hours, err := pricing.CalculateHours(b.StartTime, b.EndTime)
			if err != nil {
				hours = 0
			}
			t.count++
			t.hours += hours
			t.value += b.TotalPrice
		}
		rows = append(rows, []any{b.Date, b.StartTime, b.EndTime, t.name, b.CustomerName, b.CustomerPhone, b.TotalPrice, string(b.Status)})
	}

	ranked := make([]*total, 0, len(totals))
	for _, t := range totals {
		ranked = append(ranked, t)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count != ranked[j].count {
			return ranked[i].count > ranked[j].count
		}
		return ranked[i].name < ranked[j].name
	})
	summary := [][]any{{"Court", "Bookings", "Hours", "Booking value (Rp)"}}
	for _, t := range ranked {
		summary = append(summary, []any{t.name, t.count, t.hours, t.value})
	}

	f := excelize.NewFile()
	if err := f.SetSheetName("Sheet1", "Summary"); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet("Bookings"); err != nil {
		return nil, err
	}
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	for sheet, data := range map[string][][]any{"Summary": summary, "Bookings": rows} {
		for i, row := range data {
			cell, err := excelize.CoordinatesToCellName(1, i+1)
			if err != nil {
				return nil, err
			}
			if err := f.SetSheetRow(sheet, cell, &row); err != nil {
				return nil, err
			}
		}
		if err := f.SetRowStyle(sheet, 1, 1, bold); err != nil {
			return nil, err
		}
		if err := f.SetColWidth(sheet, "A", "H", 18); err != nil {
			return nil, err
		}
	}
	return f, nil
}
