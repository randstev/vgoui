package ui

import (
	"strings"
	"time"
)

// Texts are the words the library itself shows: the buttons of Message and
// Prompt, the menu of a text box, the calendar. "&" is before the letter
// that picks the item of a menu.
type Texts struct {
	OK, Cancel                                      string
	Undo, Redo, Cut, Copy, Paste, Delete, SelectAll string
	PreviousMonth, NextMonth                        string
	Months                                          [12]string
	Weekdays                                        [7]string // short, from Sunday
	FirstDay                                        time.Weekday
	Date                                            string // how DateButton shows a date, as for time.Format

	// of tables
	SortUp, SortDown, SortNone, Filter, FilterNone, FiltersNone, FilterHint string
	GroupBy, Ungroup, GroupHere, ExpandAll, CollapseAll                     string
	Pin, PinLeft, PinRight, PinNone, SizeToFit, SizeAllToFit                string
	HideColumn, Columns, ShowAll, Search, Clear, Close, AllValues, Blank    string
	NotNumber, NotDate, NoRows                                              string
	PressKeys, NoMatches, AllTabs                                           string    // of a KeyCapture, a QuickPick, a TabStrip
	ResetZoom, CopyPicture, CopyData                                        string    // of charts
	Today, Target, Close2                                                   string    // of charts: a Gantt's line, a bullet's mark, a price's
	OHLC                                                                    [4]string // open, high, low, close: short
	Total                                                                   string    // of a donut's middle
	Hours, Days, MonthsShort, Years                                         string    // how long: 3 d
	NotShown                                                                string    // of charts: what has no room, after its name: 2016–2018 not shown
	StepDone, StepNow                                                       string    // of Steps, for screen readers
	RightToLeft                                                             bool      // the language is written so: the windows are mirrored (see Ctx.SetRTL)
}

var texts = english

var english = Texts{
	OK: "OK", Cancel: "Cancel",
	Undo: "&Undo", Redo: "&Redo", Cut: "Cu&t", Copy: "&Copy", Paste: "&Paste", Delete: "&Delete", SelectAll: "Select &all",
	PreviousMonth: "Previous month", NextMonth: "Next month",
	Months: [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September",
		"October", "November", "December"},
	Weekdays: [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"},
	FirstDay: time.Monday, Date: "2006-01-02",
	SortUp: "Sort &ascending", SortDown: "Sort &descending", SortNone: "&Unsorted", Filter: "&Filter…",
	FilterNone: "C&lear the filter", FiltersNone: "Clear all the filters", FilterHint: "abc, =abc, > 5, 1..9",
	GroupBy: "&Group by this column", Ungroup: "Un&group", GroupHere: "Drag a title here to group by it",
	ExpandAll: "&Expand all", CollapseAll: "C&ollapse all",
	Pin: "&Pin", PinLeft: "To the &left", PinRight: "To the &right", PinNone: "&Not pinned",
	SizeToFit: "&Size to fit", SizeAllToFit: "Size all to fi&t", HideColumn: "&Hide the column", Columns: "&Columns",
	ShowAll: "Show &all", Search: "Search", Clear: "Clear", Close: "Close", AllValues: "(All)", Blank: "(Blank)",
	NotNumber: "Not a number", NotDate: "Not a date: 2006-01-02", NoRows: "No rows",
	PressKeys: "Press the keys", NoMatches: "Nothing found", AllTabs: "All tabs",
	ResetZoom: "&Reset the zoom", CopyPicture: "Copy the &picture", CopyData: "Copy the &data",
	Today: "Today", Target: "target", Close2: "Close", OHLC: [4]string{"O", "H", "L", "C"},
	Hours: "h", Days: "d", MonthsShort: "mo", Years: "y", Total: "Total", NotShown: "not shown",
	StepDone: "done", StepNow: "current step",
}

var russian = Texts{
	OK: "ОК", Cancel: "Отмена",
	Undo: "&Отменить", Redo: "&Повторить", Cut: "&Вырезать", Copy: "&Копировать", Paste: "Вст&авить",
	Delete: "&Удалить", SelectAll: "Выделить в&сё",
	PreviousMonth: "Предыдущий месяц", NextMonth: "Следующий месяц",
	Months: [12]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь",
		"Октябрь", "Ноябрь", "Декабрь"},
	Weekdays: [7]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"},
	FirstDay: time.Monday, Date: "02.01.2006",
	SortUp: "По &возрастанию", SortDown: "По &убыванию", SortNone: "&Без сортировки", Filter: "&Фильтр…",
	FilterNone: "&Снять фильтр", FiltersNone: "Снять все фильтры", FilterHint: "abc, =abc, > 5, 1..9",
	GroupBy: "&Группировать по колонке", Ungroup: "&Разгруппировать", GroupHere: "Перетащите сюда заголовок, чтобы группировать",
	ExpandAll: "Р&азвернуть все", CollapseAll: "Св&ернуть все",
	Pin: "&Закрепить", PinLeft: "С&лева", PinRight: "С&права", PinNone: "&Не закреплять",
	SizeToFit: "&По содержимому", SizeAllToFit: "Все по сод&ержимому", HideColumn: "Скр&ыть колонку", Columns: "&Колонки",
	ShowAll: "Показать &все", Search: "Поиск", Clear: "Сбросить", Close: "Закрыть", AllValues: "(Все)", Blank: "(Пусто)",
	NotNumber: "Не число", NotDate: "Не дата: 02.01.2006", NoRows: "Нет строк",
	PressKeys: "Нажмите клавиши", NoMatches: "Ничего не найдено", AllTabs: "Все вкладки",
	ResetZoom: "&Сбросить масштаб", CopyPicture: "Копировать &рисунок", CopyData: "Копировать &данные",
	Today: "Сегодня", Target: "цель", Close2: "Закрытие", OHLC: [4]string{"О", "М", "Мн", "З"},
	Hours: "ч", Days: "дн", MonthsShort: "мес", Years: "г", Total: "Всего", NotShown: "не показаны",
	StepDone: "выполнен", StepNow: "текущий шаг",
}

// localTime formats t by the layout with the months and the weekdays in
// the words of the texts (Go writes them in English)
func localTime(t time.Time, layout string) string {
	out := t.Format(layout)
	if texts.Months == english.Months {
		return out
	}
	short := func(s string) string { // the first three letters
		r := []rune(s)
		return string(r[:min(3, len(r))])
	}
	if strings.Contains(layout, "January") {
		out = strings.Replace(out, t.Month().String(), texts.Months[t.Month()-1], 1)
	} else if strings.Contains(layout, "Jan") {
		out = strings.Replace(out, t.Month().String()[:3], short(texts.Months[t.Month()-1]), 1)
	}
	if strings.Contains(layout, "Mon") {
		out = strings.Replace(out, t.Weekday().String()[:3], texts.Weekdays[t.Weekday()], 1)
	}
	return out
}

// TextsFor are the library's words in a language like "ru" or "ru-RU":
// English, Russian, Hebrew and Arabic are known (the last two right to
// left); others get English. A program in another
// language changes what it gets:
//
//	t := ui.TextsFor("en")
//	t.Cancel = "Abbrechen"
//	ui.SetTexts(t)
func TextsFor(language string) Texts {
	l, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(language), "_", "-"), "-")
	switch l {
	case "ru":
		return russian
	case "he", "iw":
		return hebrew // texts_rtl.go
	case "ar":
		return arabic
	}
	return english
}

// SetTexts changes the words the library shows in all the windows, from
// English at the start. Call it before Run, or on the UI thread:
//
//	ui.SetTexts(ui.TextsFor(ui.SystemLanguage()))
func SetTexts(t Texts) {
	texts = t
}
