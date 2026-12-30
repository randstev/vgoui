package ui

import "time"

// The words of the library in Hebrew and in Arabic: written right to
// left, so the windows are mirrored while they are the Texts

var hebrew = Texts{
	OK: "אישור", Cancel: "ביטול",
	Undo: "בטל", Redo: "בצע שוב", Cut: "גזור", Copy: "העתק", Paste: "הדבק", Delete: "מחק", SelectAll: "בחר הכול",
	PreviousMonth: "החודש הקודם", NextMonth: "החודש הבא",
	Months: [12]string{"ינואר", "פברואר", "מרץ", "אפריל", "מאי", "יוני", "יולי", "אוגוסט", "ספטמבר",
		"אוקטובר", "נובמבר", "דצמבר"},
	Weekdays: [7]string{"א׳", "ב׳", "ג׳", "ד׳", "ה׳", "ו׳", "ש׳"},
	FirstDay: time.Sunday, Date: "02/01/2006",
	SortUp: "מיון בסדר עולה", SortDown: "מיון בסדר יורד", SortNone: "ללא מיון", Filter: "סינון…",
	FilterNone: "ניקוי הסינון", FiltersNone: "ניקוי כל הסינונים", FilterHint: "abc, =abc, > 5, 1..9",
	GroupBy: "קיבוץ לפי עמודה זו", Ungroup: "ביטול הקיבוץ", GroupHere: "גררו כותרת לכאן כדי לקבץ לפיה",
	ExpandAll: "הרחבת הכול", CollapseAll: "כיווץ הכול",
	Pin: "הצמדה", PinLeft: "לשמאל", PinRight: "לימין", PinNone: "ללא הצמדה",
	SizeToFit: "התאמה לתוכן", SizeAllToFit: "התאמת הכול לתוכן", HideColumn: "הסתרת העמודה", Columns: "עמודות",
	ShowAll: "הצגת הכול", Search: "חיפוש", Clear: "ניקוי", Close: "סגירה", AllValues: "(הכול)", Blank: "(ריק)",
	NotNumber: "לא מספר", NotDate: "לא תאריך: 02/01/2006", NoRows: "אין שורות",
	ResetZoom: "איפוס התקריב", CopyPicture: "העתקת התמונה", CopyData: "העתקת הנתונים",
	Today: "היום", Target: "יעד", Close2: "סגירה", OHLC: [4]string{"פ", "ג", "נ", "ס"},
	Hours: "ש׳", Days: "י׳", MonthsShort: "ח׳", Years: "שנ׳", Total: "סה״כ", NotShown: "לא מוצגים",
	StepDone: "הושלם", StepNow: "השלב הנוכחי",
	RightToLeft: true,
}

var arabic = Texts{
	OK: "موافق", Cancel: "إلغاء",
	Undo: "تراجع", Redo: "إعادة", Cut: "قص", Copy: "نسخ", Paste: "لصق", Delete: "حذف", SelectAll: "تحديد الكل",
	PreviousMonth: "الشهر السابق", NextMonth: "الشهر التالي",
	Months: [12]string{"يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو", "يوليو", "أغسطس", "سبتمبر",
		"أكتوبر", "نوفمبر", "ديسمبر"},
	Weekdays: [7]string{"ح", "ن", "ث", "ر", "خ", "ج", "س"},
	FirstDay: time.Saturday, Date: "02/01/2006",
	SortUp: "فرز تصاعدي", SortDown: "فرز تنازلي", SortNone: "بلا فرز", Filter: "تصفية…",
	FilterNone: "مسح التصفية", FiltersNone: "مسح كل التصفيات", FilterHint: "abc, =abc, > 5, 1..9",
	GroupBy: "التجميع حسب هذا العمود", Ungroup: "إلغاء التجميع", GroupHere: "اسحب عنوانًا إلى هنا للتجميع حسبه",
	ExpandAll: "توسيع الكل", CollapseAll: "طي الكل",
	Pin: "تثبيت", PinLeft: "إلى اليسار", PinRight: "إلى اليمين", PinNone: "بلا تثبيت",
	SizeToFit: "ملاءمة المحتوى", SizeAllToFit: "ملاءمة الكل للمحتوى", HideColumn: "إخفاء العمود", Columns: "الأعمدة",
	ShowAll: "إظهار الكل", Search: "بحث", Clear: "مسح", Close: "إغلاق", AllValues: "(الكل)", Blank: "(فارغ)",
	NotNumber: "ليس رقمًا", NotDate: "ليس تاريخًا: 02/01/2006", NoRows: "لا توجد صفوف",
	ResetZoom: "إعادة ضبط التكبير", CopyPicture: "نسخ الصورة", CopyData: "نسخ البيانات",
	Today: "اليوم", Target: "الهدف", Close2: "الإغلاق", OHLC: [4]string{"ف", "أع", "أد", "غ"},
	Hours: "س", Days: "ي", MonthsShort: "ش", Years: "سنة", Total: "الإجمالي", NotShown: "غير معروضة",
	StepDone: "مكتملة", StepNow: "الخطوة الحالية",
	RightToLeft: true,
}
