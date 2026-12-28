package uiapp

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"caca/internal/memos"
)

type calCell struct {
	Key     string // "YYYY-MM-DD"
	Day     int
	InMonth bool
	IsToday bool
}

func buildCalendarGrid(year, month int) ([]calCell, int) {
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	offset := (int(first.Weekday()) + 6) % 7 // Monday = 0
	lastDay := first.AddDate(0, 1, -1).Day()
	rows := 5
	if offset+lastDay > 35 {
		rows = 6
	}
	start := first.AddDate(0, 0, -offset)
	todayKey := time.Now().Format("2006-01-02")

	total := rows * 7
	cells := make([]calCell, total)
	for i := 0; i < total; i++ {
		d := start.AddDate(0, 0, i)
		key := d.Format("2006-01-02")
		cells[i] = calCell{
			Key:     key,
			Day:     d.Day(),
			InMonth: d.Year() == year && int(d.Month()) == month,
			IsToday: key == todayKey,
		}
	}
	return cells, rows
}

func (a *appModel) splitCalendarPageView() {
	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Align(s.Stretch),
	).Children(func() {
		// Left compact calendar pane (268px, clean & quiet).
		ui.Column().Style(
			s.Width(268),
			s.Shrink(0),
			s.Height(s.Fill),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(colBorder),
			s.Padding(10, 18, 20, 20),
			s.Gap(12),
		).Children(func() {
			// Month header + Today + Prev/Next + Expand Full Calendar icon.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
				ui.Text(func() string {
					return a.trf("cal.monthFmt", a.calYear.Get(), a.calMonth.Get())
				}).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(colText))

				ui.Spacer()

				ui.ButtonBase().Style(
					s.Height(24),
					s.Padding(0, 6),
					s.Radius(5),
					s.Align(s.Center),
					s.TextColor(colTextMuted),
					s.FontSize(12),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colFlatFace), s.TextColor(colText)),
					stCalFade,
				).Label(a.trFn("cal.today")).OnClick(a.jumpCalendarToday).Children(func() {
					ui.Text(a.trFn("cal.today"))
				})

				iconButton(icChevLeft, 14, a.trFn("cal.prevMonth"), stIconBtnSm, func() { a.shiftCalendarMonth(-1) })
				iconButton(icChevRight, 14, a.trFn("cal.nextMonth"), stIconBtnSm, func() { a.shiftCalendarMonth(1) })
				iconButton(icExpand, 14, a.trFn("cal.expand"), stIconBtnSm, func() { a.setCalendarExpanded(true) })
			})

			// Weekday header row (Mon..Sun).
			ui.Dynamic(func() {
				wds := a.weekdayLabels()
				ui.Row().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					for _, wd := range wds {
						w := wd
						ui.Box().Style(
							s.Grow(1),
							s.Basis(0),
							s.Height(22),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Text(w).Style(s.FontSize(11.5), s.TextColor(colTextFaint))
						})
					}
				})
			})

			// Month date grid (clicking the already-selected day toggles whole-month view).
			ui.Dynamic(func() {
				yr := a.calYear.Get()
				mo := a.calMonth.Get()
				cells, rows := buildCalendarGrid(yr, mo)

				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					for r := 0; r < rows; r++ {
						rowIdx := r
						ui.Row().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
							for c := 0; c < 7; c++ {
								cell := cells[rowIdx*7+c]
								a.calendarDayCell(cell)
							}
						})
					}
				})
			})
		})

		// Right memo feed (no redundant subheader!).
		a.memoFeedListView("cal.empty")
	})
}

func (a *appModel) calendarDayCell(cell calCell) {
	countMemo := ui.NewMemo(func() int {
		return a.calCounts.Get()[cell.Key]
	})
	selected := ui.NewMemo(func() bool {
		return a.calDay.Get() == cell.Key
	})

	ui.ButtonBase().Style(
		s.Grow(1),
		s.Basis(0),
		s.Height(34),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.BorderWidth(1),
		stCalFade,
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(a.accentColor()),
					s.BorderColor(a.accentColor()),
					s.TextColor(a.accentFG()),
				)
			}
			border := colTransparent
			if cell.IsToday {
				border = colBorderHover
			}
			txt := colText
			if !cell.InMonth {
				txt = colTextFaint
			}
			return s.Of(
				s.Background(colTransparent),
				s.BorderColor(border),
				s.TextColor(txt),
				s.Hover(s.Background(colFlatFace)),
			)
		}),
	).
		Label(cell.Key).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
				if !cell.InMonth {
					if t, err := time.ParseInLocation("2006-01-02", cell.Key, time.Local); err == nil {
						a.calYear.Set(t.Year())
						a.calMonth.Set(int(t.Month()))
					}
				}
				a.calDay.Set(cell.Key)
				a.openNewMemoEditor(cell.Key)
			}
		}).
		OnClick(func() {
			if a.editorOpen.Peek() {
				return
			}
			if !cell.InMonth {
				if t, err := time.ParseInLocation("2006-01-02", cell.Key, time.Local); err == nil {
					a.calYear.Set(t.Year())
					a.calMonth.Set(int(t.Month()))
				}
			}
			a.toggleCalendarDay(cell.Key)
		}).
		Children(func() {
			// Fixed-height dot slot ALWAYS rendered so day numbers align identically whether memos exist or not!
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(2)).Children(func() {
				ui.Text(fmt.Sprintf("%d", cell.Day)).Style(
					s.FontSize(12.5),
					s.Dynamic(func() s.Attr {
						if cell.IsToday || selected.Get() {
							return s.FontWeight(s.Semibold)
						}
						return s.FontWeight(s.Regular)
					}),
				)
				ui.Box().Style(
					s.Size(4, 4),
					s.Radius(2),
					stCalFade,
					s.Dynamic(func() s.Attr {
						if countMemo.Get() <= 0 {
							return s.Background(colTransparent)
						}
						if selected.Get() {
							return s.Of(s.Background(a.accentFG()), s.Opacity(0.85))
						}
						return s.Background(a.accentColor())
					}),
				)
			})
		})
}

// fullCalendarPageView renders the expanded full-month calendar showing each day's key memos inline.
func (a *appModel) fullCalendarPageView() {
	ui.Column().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Padding(0, 16, 14, 16),
		s.Gap(6),
	).Children(func() {
		// Weekday labels
		ui.Dynamic(func() {
			wds := a.weekdayLabels()
			ui.Row().Style(s.Width(s.Fill), s.Shrink(0)).Children(func() {
				for _, wd := range wds {
					w := wd
					ui.Box().Style(s.Grow(1), s.Basis(0), s.PaddingLeft(8)).Children(func() {
						ui.Text(w).Style(s.FontSize(11.5), s.TextColor(colTextFaint))
					})
				}
			})
		})

		// Full month grid with Sunbeam 1px gap over colBorder (never doubled borders!).
		ui.Dynamic(func() {
			yr := a.calYear.Get()
			mo := a.calMonth.Get()
			cells, rows := buildCalendarGrid(yr, mo)

			ui.Column().Style(
				s.Grow(1),
				s.MinHeight(0),
				s.Width(s.Fill),
				s.Gap(1),
				s.Background(colBorder),
				s.BorderWidth(1),
				s.BorderColor(colBorder),
				s.Radius(10),
				s.Overflow(s.Clip),
			).Children(func() {
				for r := 0; r < rows; r++ {
					rowIdx := r
					ui.Row().Style(
						s.Grow(1),
						s.Basis(0),
						s.MinHeight(0),
						s.Width(s.Fill),
						s.Gap(1),
					).Children(func() {
						for c := 0; c < 7; c++ {
							cell := cells[rowIdx*7+c]
							a.fullCalendarCell(cell)
						}
					})
				}
			})
		})
	})
}

func (a *appModel) fullCalendarCell(cell calCell) {
	dayMemos := ui.NewMemoFunc(func() []memos.Memo {
		if !cell.InMonth {
			return nil
		}
		return a.monthByDay.Get()[cell.Key]
	}, nil)

	var pillDblClickedAt time.Time

	ui.Column().Style(
		s.Grow(1),
		s.Basis(0),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Height(s.Fill),
		s.Background(colCard),
		s.Padding(6),
		s.Gap(4),
		s.Overflow(s.Clip),
		stCalFade,
		s.Dynamic(func() s.Attr {
			if !cell.InMonth {
				return s.Opacity(0.45)
			}
			return s.Hover(s.Background(colBackground))
		}),
	).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			if time.Since(pillDblClickedAt) < 150*time.Millisecond {
				return
			}
			if !cell.InMonth {
				if t, err := time.ParseInLocation("2006-01-02", cell.Key, time.Local); err == nil {
					a.calYear.Set(t.Year())
					a.calMonth.Set(int(t.Month()))
				}
			}
			a.calDay.Set(cell.Key)
			a.openNewMemoEditor(cell.Key)
		}
	}).Children(func() {
		// Day number row (+ overflow count if > 3 memos)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Shrink(0)).Children(func() {
			ui.ButtonBase().Style(
				s.Size(22, 22),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				stCalFade,
				s.Dynamic(func() s.Attr {
					if cell.IsToday {
						return s.Of(s.Background(a.accentColor()), s.TextColor(a.accentFG()))
					}
					return s.Of(s.Background(colTransparent), s.TextColor(colText), s.Hover(s.Background(colFlatFace)))
				}),
			).
				Label(cell.Key).
				OnClick(func() {
					if !cell.InMonth {
						if t, err := time.ParseInLocation("2006-01-02", cell.Key, time.Local); err == nil {
							a.calYear.Set(t.Year())
							a.calMonth.Set(int(t.Month()))
						}
					}
					a.calDay.Set(cell.Key)
					a.setCalendarExpanded(false)
				}).
				Children(func() {
					ui.Text(fmt.Sprintf("%d", cell.Day)).Style(
						s.FontSize(11.5),
						s.Dynamic(func() s.Attr {
							if cell.IsToday {
								return s.FontWeight(s.Semibold)
							}
							return s.FontWeight(s.Medium)
						}),
					)
				})

			ui.Spacer()

			ui.Show(func() bool { return len(dayMemos.Get()) > 3 }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("+%d", len(dayMemos.Get())-3)
				}).Style(s.FontSize(10.5), s.TextColor(colTextFaint))
			})
		})

		// Up to 3 inline memo preview pills (double-click enters Editor; calExpanded stays true on return!)
		ui.Dynamic(func() {
			list := dayMemos.Get()
			if len(list) == 0 {
				return
			}
			limit := min(len(list), 3)
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				for i := 0; i < limit; i++ {
					m := list[i]
					title := memoPreviewLine(m)
					ui.Row().Group().Style(
						s.Width(s.Fill),
						s.Padding(2, 3, 2, 6),
						s.Radius(5),
						s.Align(s.Center),
						s.Gap(3),
						s.Cursor(s.CursorPointer),
						stCalFade,
						s.Dynamic(func() s.Attr {
							if m.Pinned {
								return s.Of(s.Background(a.accentSoft()), s.Hover(s.Background(colFlatHover)))
							}
							return s.Of(s.Background(colFlatFace), s.Hover(s.Background(colFlatHover)))
						}),
					).
						Tooltip(title).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
								pillDblClickedAt = time.Now()
								a.openEditMemoEditor(m)
							}
						}).
						Children(func() {
							ui.Text(title).Style(
								s.Grow(1),
								s.MinWidth(0),
								s.FontSize(11.5),
								s.TextColor(colText),
								s.SingleLine(true),
								s.Dynamic(func() s.Attr {
									if m.Pinned {
										return s.FontWeight(s.Medium)
									}
									return s.FontWeight(s.Regular)
								}),
							)
							ui.ButtonBase().Style(
								s.Size(18, 18),
								s.Radius(4),
								s.Shrink(0),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.TextColor(colTextFaint),
								s.Cursor(s.CursorPointer),
								s.Opacity(0),
								s.GroupHover(s.Opacity(1)),
								s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)),
								stCalFade,
							).
								Label(a.trFn("memo.delete")).
								Tooltip(a.trFn("memo.delete")).
								OnClick(func() {
									pillDblClickedAt = time.Now()
									a.confirmDeleteMemo(m)
								}).
								Children(func() {
									ui.Icon(icTrash).Style(s.Size(11, 11))
								})
						})
				}
			})
		})
	})
}

func memoPreviewLine(m memos.Memo) string {
	if t := strings.TrimSpace(m.Property.Title); t != "" {
		return t
	}
	for _, raw := range strings.Split(m.Content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		line = strings.TrimLeft(line, "#>-*[]xX ")
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	if s := strings.TrimSpace(m.Snippet); s != "" {
		return s
	}
	return "..."
}
