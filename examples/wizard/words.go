package wizard

// The words of the program in English, Russian and Hebrew. "&" is before
// the letter that Alt picks; the Russian and the Hebrew have none, as
// their letters are not on the keys the library knows.

const (
	en = iota
	ru
	he
)

// languages are the codes of TextsFor, and the names shown, each in its own
var languages = [...]struct{ code, name string }{{"en", "English"}, {"ru", "Русский"}, {"he", "עברית"}}

var words = map[string][3]string{
	"app":      {"Aurora Notes Setup", "Установка Aurora Notes", "התקנת Aurora Notes"},
	"language": {"&Language:", "Язык:", "שפה:"},
	"dark":     {"&Dark", "Тёмная", "כהה"},
	"settings": {"&Settings…", "Настройки…", "הגדרות…"},

	"step.welcome":    {"Welcome", "Начало", "פתיחה"},
	"step.licence":    {"Licence", "Лицензия", "רישיון"},
	"step.account":    {"Account", "Учётная запись", "חשבון"},
	"step.components": {"Components", "Компоненты", "רכיבים"},
	"step.folder":     {"Folder", "Папка", "תיקייה"},
	"step.install":    {"Install", "Установка", "התקנה"},
	"step.finish":     {"Finish", "Готово", "סיום"},
	"step.of":         {"Step %d of %d: %s", "Шаг %d из %d: %s", "שלב %d מתוך %d: %s"},
	"steps":           {"Steps of the setup", "Шаги установки", "שלבי ההתקנה"},

	"back":    {"&Back", "Назад", "הקודם"},
	"next":    {"&Next", "Далее", "הבא"},
	"install": {"&Install", "Установить", "התקנה"},
	"finish":  {"&Finish", "Готово", "סיום"},
	"cancel":  {"Cancel", "Отмена", "ביטול"},

	"leave.title": {"Leave the setup?", "Прервать установку?", "לצאת מההתקנה?"},
	"leave.text":  {"Aurora Notes will not be installed.", "Aurora Notes не будет установлена.", "Aurora Notes לא תותקן."},
	"leave":       {"Leave", "Прервать", "יציאה"},
	"stay":        {"Stay", "Продолжить", "הישארות"},

	"welcome.title": {"Welcome to Aurora Notes", "Добро пожаловать в Aurora Notes", "ברוכים הבאים ל־Aurora Notes"},
	"welcome.text": {
		"This wizard installs Aurora Notes on this computer. It takes a few minutes.\nClose other programs before you go on. Press Next to begin, or Cancel to leave.",
		"Мастер установит Aurora Notes на этот компьютер. Это займёт несколько минут.\nЗакройте другие программы, прежде чем продолжить. Нажмите «Далее», чтобы начать, или «Отмена», чтобы выйти.",
		"האשף יתקין את Aurora Notes במחשב זה. ההתקנה תימשך כמה דקות.\nסגרו תוכניות אחרות לפני שתמשיכו. לחצו על \"הבא\" כדי להתחיל, או על \"ביטול\" כדי לצאת.",
	},
	"welcome.keys": {
		"Keys: Tab moves on, Enter goes to the next step, Escape cancels, Alt with an underlined letter picks.",
		"Клавиши: Tab — дальше, Enter — следующий шаг, Escape — отмена.",
		"מקשים: Tab מעביר הלאה, Enter לשלב הבא, Escape מבטל.",
	},

	"licence.title": {"Licence agreement", "Лицензионное соглашение", "הסכם רישיון"},
	"licence.read":  {"Read the licence to the end and accept it to go on.", "Прочитайте лицензию и примите её, чтобы продолжить.", "קראו את הרישיון עד סופו וקבלו אותו כדי להמשיך."},
	"licence.text": {
		"1. Grant. You may install and use Aurora Notes on any number of computers you own or control, for any lawful purpose.\n\n" +
			"2. Your notes. Your notes are yours. Aurora Notes does not send them anywhere unless you turn on synchronisation, and then only to the server you choose.\n\n" +
			"3. Updates. Aurora Notes may check for updates. You can turn this off in the settings at any time.\n\n" +
			"4. No warranty. The program is provided as it is, without any warranty. The authors are not liable for any damage that comes from its use, including the loss of data.\n\n" +
			"5. Redistribution. You may give copies of the installer to others, unchanged, with this licence.\n\n" +
			"6. Third parties. Aurora Notes contains fonts under the SIL Open Font Licence and code under the BSD licence; their notices are in the folder of the program.\n\n" +
			"7. Termination. This licence ends if you break its terms. You must then remove the program.\n\n" +
			"8. Law. This licence is governed by the law of the place where you live.",
		"1. Права. Вы можете устанавливать и использовать Aurora Notes на любом числе своих компьютеров для любых законных целей.\n\n" +
			"2. Ваши заметки. Заметки принадлежат вам. Aurora Notes никуда их не отправляет, пока вы не включите синхронизацию, и тогда — только на выбранный вами сервер.\n\n" +
			"3. Обновления. Aurora Notes может проверять обновления. Это можно отключить в настройках.\n\n" +
			"4. Без гарантий. Программа предоставляется «как есть». Авторы не отвечают за ущерб от её использования, включая потерю данных.\n\n" +
			"5. Распространение. Вы можете передавать копии установщика без изменений вместе с этой лицензией.\n\n" +
			"6. Третьи стороны. Aurora Notes содержит шрифты под лицензией SIL Open Font и код под лицензией BSD; их тексты лежат в папке программы.\n\n" +
			"7. Прекращение. Лицензия прекращается при нарушении её условий; тогда программу нужно удалить.\n\n" +
			"8. Право. Лицензия регулируется правом места, где вы живёте.",
		"1. הרשאה. מותר להתקין את Aurora Notes ולהשתמש בה בכל מספר של מחשבים שבבעלותכם, לכל מטרה חוקית.\n\n" +
			"2. הפתקים שלכם. הפתקים שייכים לכם. Aurora Notes אינה שולחת אותם לשום מקום אלא אם תפעילו סנכרון, ואז רק לשרת שתבחרו.\n\n" +
			"3. עדכונים. Aurora Notes עשויה לבדוק אם יש עדכונים. אפשר לכבות זאת בהגדרות בכל עת.\n\n" +
			"4. ללא אחריות. התוכנה מסופקת כמות שהיא, ללא כל אחריות. המחברים אינם אחראים לנזק כלשהו שנגרם משימוש בה, לרבות אובדן נתונים.\n\n" +
			"5. הפצה. מותר למסור עותקים של תוכנית ההתקנה לאחרים, ללא שינוי, יחד עם רישיון זה.\n\n" +
			"6. צדדים שלישיים. Aurora Notes כוללת גופנים ברישיון SIL Open Font וקוד ברישיון BSD; ההודעות שלהם נמצאות בתיקיית התוכנה.\n\n" +
			"7. סיום. רישיון זה מסתיים אם תפרו את תנאיו, ואז יש להסיר את התוכנה.\n\n" +
			"8. דין. על רישיון זה חל הדין של המקום שבו אתם גרים.",
	},
	"licence.accept": {"I &accept the terms of the licence", "Я принимаю условия лицензии", "אני מקבל/ת את תנאי הרישיון"},

	"account.title":    {"Create your account", "Создайте учётную запись", "יצירת חשבון"},
	"account.name":     {"&Full name", "Полное имя", "שם מלא"},
	"account.email":    {"&E-mail", "Электронная почта", "דוא\"ל"},
	"account.password": {"&Password", "Пароль", "סיסמה"},
	"account.confirm":  {"C&onfirm the password", "Повторите пароль", "אימות הסיסמה"},
	"account.show":     {"Show the password", "Показать пароль", "הצגת הסיסמה"},
	"account.hide":     {"Hide the password", "Скрыть пароль", "הסתרת הסיסמה"},
	"account.required": {"Fields marked * are required.", "Поля со звёздочкой * обязательны.", "שדות המסומנים ב־* הם חובה."},
	"strength":         {"Strength: %s", "Надёжность: %s", "חוזק: %s"},
	"strength.0":       {"very weak", "очень слабый", "חלשה מאוד"},
	"strength.1":       {"weak", "слабый", "חלשה"},
	"strength.2":       {"fair", "средний", "סבירה"},
	"strength.3":       {"good", "хороший", "טובה"},
	"strength.4":       {"strong", "сильный", "חזקה"},
	"err.name":         {"Enter your name", "Введите имя", "הזינו את שמכם"},
	"err.email":        {"Enter your e-mail address", "Введите адрес почты", "הזינו כתובת דוא\"ל"},
	"err.email.form":   {"Enter an address like name@example.com", "Введите адрес вида name@example.com", "הזינו כתובת כמו name@example.com"},
	"err.pw.short":     {"Use at least 8 characters", "Не меньше 8 символов", "לפחות 8 תווים"},
	"err.pw.weak":      {"The password is too easy to guess: add words, digits or signs", "Пароль слишком простой: добавьте слова, цифры или знаки", "הסיסמה קלה מדי לניחוש: הוסיפו מילים, ספרות או סימנים"},
	"err.pw.differ":    {"The passwords differ", "Пароли не совпадают", "הסיסמאות אינן תואמות"},

	"components.title": {"Choose the components", "Выберите компоненты", "בחירת רכיבים"},
	"c.app":            {"Aurora Notes (required)", "Aurora Notes (обязательно)", "Aurora Notes (חובה)"},
	"c.docs":           {"&Documentation", "Документация", "תיעוד"},
	"c.guide":          {"User guide", "Руководство", "מדריך למשתמש"},
	"c.api":            {"API reference", "Справочник API", "תיעוד API"},
	"c.examples":       {"Example notebooks", "Примеры блокнотов", "מחברות לדוגמה"},
	"c.langs":          {"Language &packs", "Языковые пакеты", "חבילות שפה"},
	"c.ru":             {"Russian", "Русский", "רוסית"},
	"c.he":             {"Hebrew", "Иврит", "עברית"},
	"c.ar":             {"Arabic", "Арабский", "ערבית"},
	"c.shortcut":       {"Desktop &shortcut", "Ярлык на рабочем столе", "קיצור דרך בשולחן העבודה"},
	"space.needed":     {"Space needed:", "Нужно места:", "נפח נדרש:"},
	"space.free":       {"Space available:", "Свободно:", "נפח פנוי:"},
	"mb":               {"%d MB", "%d МБ", "%d MB"},
	"gb":               {"%.1f GB", "%.1f ГБ", "%.1f GB"},

	"folder.title":   {"Choose the folder", "Выберите папку", "בחירת תיקייה"},
	"folder.to":      {"&Install to:", "Папка установки:", "התקנה אל:"},
	"folder.browse":  {"&Browse…", "Обзор…", "עיון…"},
	"folder.choose":  {"Choose the folder of Aurora Notes", "Выберите папку Aurora Notes", "בחרו את התיקייה של Aurora Notes"},
	"folder.menu":    {"Create a &Start menu entry", "Добавить в меню «Пуск»", "יצירת קיצור בתפריט התחל"},
	"folder.all":     {"Install for &all users", "Установить для всех пользователей", "התקנה לכל המשתמשים"},
	"err.folder":     {"Choose a folder", "Выберите папку", "בחרו תיקייה"},
	"err.folder.abs": {"Give the whole path, like /opt/aurora or C:\\Aurora", "Укажите полный путь, например /opt/aurora или C:\\Aurora", "הזינו נתיב מלא, כמו ‎/opt/aurora או ‎C:\\Aurora"},

	"installing":      {"Installing Aurora Notes…", "Установка Aurora Notes…", "מתקין את Aurora Notes…"},
	"installed":       {"Aurora Notes is installed.", "Aurora Notes установлена.", "Aurora Notes הותקנה."},
	"copying":         {"Copying %s", "Копирование %s", "מעתיק %s"},
	"log":             {"Details", "Подробности", "פרטים"},
	"stop.title":      {"Stop the installation?", "Остановить установку?", "לעצור את ההתקנה?"},
	"stop.text":       {"The files copied so far will be removed.", "Уже скопированные файлы будут удалены.", "הקבצים שכבר הועתקו יוסרו."},
	"stop":            {"Stop", "Остановить", "עצירה"},
	"go.on":           {"Go on", "Продолжить", "המשך"},
	"stopped":         {"The installation was stopped", "Установка остановлена", "ההתקנה נעצרה"},
	"finish.title":    {"All done", "Готово", "הכול מוכן"},
	"finish.text":     {"Aurora Notes is installed in %s.", "Aurora Notes установлена в %s.", "Aurora Notes הותקנה ב־‎%s‏."},
	"finish.launch":   {"&Launch Aurora Notes now", "Запустить Aurora Notes", "הפעלת Aurora Notes עכשיו"},
	"finish.settings": {"Open the settings", "Открыть настройки", "פתיחת ההגדרות"},

	// the settings
	"s.title":    {"Settings", "Настройки", "הגדרות"},
	"s.search":   {"Search the settings", "Поиск настроек", "חיפוש בהגדרות"},
	"s.found":    {"%d settings found", "Найдено настроек: %d", "נמצאו %d הגדרות"},
	"s.none":     {"No setting matches “%s”.", "Ничего не найдено по запросу «%s».", "אין הגדרה שמתאימה ל־„%s”."},
	"s.reset":    {"Reset to the default", "Вернуть по умолчанию", "איפוס לברירת המחדל"},
	"s.modified": {"modified", "изменено", "שונה"},
	"s.ok":       {"OK", "ОК", "אישור"},
	"s.apply":    {"&Apply", "Применить", "החלה"},
	"s.discard":  {"Discard the changes?", "Отменить изменения?", "לבטל את השינויים?"},
	"s.unsaved":  {"Some settings were changed and not applied.", "Изменённые настройки не применены.", "חלק מההגדרות שונו ולא הוחלו."},
	"s.drop":     {"Discard", "Отменить", "ביטול השינויים"},
	"s.keep":     {"Keep editing", "Вернуться", "המשך עריכה"},

	"p.general":    {"General", "Общие", "כללי"},
	"p.appearance": {"Appearance", "Внешний вид", "מראה"},
	"p.editor":     {"Editor", "Редактор", "עורך"},
	"p.keys":       {"Keyboard", "Клавиатура", "מקלדת"},
	"p.privacy":    {"Privacy", "Конфиденциальность", "פרטיות"},
	"p.updates":    {"Updates", "Обновления", "עדכונים"},

	"g.last":       {"Open the last notebook at start", "Открывать последний блокнот при запуске", "פתיחת המחברת האחרונה בהפעלה"},
	"g.last.d":     {"Aurora Notes opens where you left it.", "Aurora Notes откроется там, где вы остановились.", "Aurora Notes תיפתח במקום שבו הפסקתם."},
	"g.save":       {"Save every", "Сохранять каждые", "שמירה כל"},
	"g.save.d":     {"How often a note being written is saved.", "Как часто сохраняется заметка, которую вы пишете.", "באיזו תדירות נשמר פתק בזמן הכתיבה."},
	"u.min":        {"min", "мин", "דק׳"},
	"g.lang":       {"Language", "Язык", "שפה"},
	"g.lang.d":     {"The language of menus, buttons and messages.", "Язык меню, кнопок и сообщений.", "השפה של התפריטים, הכפתורים וההודעות."},
	"g.start":      {"Start with the system", "Запускать вместе с системой", "הפעלה עם המערכת"},
	"g.start.d":    {"Aurora Notes waits in the tray.", "Aurora Notes ждёт в области уведомлений.", "Aurora Notes ממתינה במגש המערכת."},
	"a.theme":      {"Theme", "Тема", "ערכת נושא"},
	"a.theme.d":    {"The colours of the windows.", "Цвета окон.", "הצבעים של החלונות."},
	"a.light":      {"Light", "Светлая", "בהירה"},
	"a.light.d":    {"Dark text on white", "Тёмный текст на белом", "טקסט כהה על לבן"},
	"a.darkt":      {"Dark", "Тёмная", "כהה"},
	"a.darkt.d":    {"Light text on black, for the night", "Светлый текст на чёрном, для ночи", "טקסט בהיר על שחור, ללילה"},
	"a.system":     {"System", "Как в системе", "כמו במערכת"},
	"a.system.d":   {"As the desktop is", "Как настроено в системе", "כמו בשולחן העבודה"},
	"a.accent":     {"Accent colour", "Цвет акцента", "צבע הדגשה"},
	"a.accent.d":   {"The colour of what is chosen and of buttons.", "Цвет выделения и кнопок.", "הצבע של מה שנבחר ושל הכפתורים."},
	"a.size":       {"Font size", "Размер шрифта", "גודל הגופן"},
	"a.size.d":     {"The size of the text of notes.", "Размер текста заметок.", "גודל הטקסט של הפתקים."},
	"u.px":         {"px", "пкс", "פיקס׳"},
	"a.density":    {"Density", "Плотность", "צפיפות"},
	"a.density.d":  {"How much room there is around things.", "Сколько места вокруг элементов.", "כמה מקום יש סביב הרכיבים."},
	"d.compact":    {"Compact", "Компактно", "דחוס"},
	"d.compact.d":  {"More on the screen", "Больше на экране", "יותר על המסך"},
	"d.normal":     {"Normal", "Обычно", "רגיל"},
	"d.normal.d":   {"The default", "По умолчанию", "ברירת המחדל"},
	"d.roomy":      {"Comfortable", "Просторно", "מרווח"},
	"d.roomy.d":    {"Easier to touch", "Удобнее для касаний", "נוח יותר למגע"},
	"e.tab":        {"Tab width", "Ширина табуляции", "רוחב טאב"},
	"e.tab.d":      {"How many spaces a tab is wide.", "Сколько пробелов в табуляции.", "כמה רווחים ברוחב טאב."},
	"u.spaces":     {"spaces", "пробелов", "רווחים"},
	"e.wrap":       {"Wrap long lines", "Переносить длинные строки", "גלישת שורות ארוכות"},
	"e.wrap.d":     {"Lines go on below instead of to the right.", "Строки продолжаются ниже, а не вправо.", "שורות ממשיכות למטה ולא הצידה."},
	"e.spell":      {"Check the spelling", "Проверять орфографию", "בדיקת איות"},
	"e.spell.d":    {"Words not in the dictionary are underlined.", "Слова не из словаря подчёркиваются.", "מילים שאינן במילון מסומנות בקו."},
	"e.line":       {"Line spacing", "Межстрочный интервал", "מרווח בין שורות"},
	"e.line.d":     {"The room between the lines of a note.", "Расстояние между строками заметки.", "המרווח בין שורות הפתק."},
	"k.new":        {"New note", "Новая заметка", "פתק חדש"},
	"k.new.d":      {"Click and press the keys; Backspace clears.", "Нажмите на поле и клавиши; Backspace очищает.", "לחצו על השדה והקישו את המקשים; Backspace מנקה."},
	"k.find":       {"Search", "Поиск", "חיפוש"},
	"k.find.d":     {"Finds in all the notebooks.", "Ищет во всех блокнотах.", "חיפוש בכל המחברות."},
	"k.switch":     {"Quick switcher", "Быстрый переход", "מעבר מהיר"},
	"k.switch.d":   {"Goes to a note by its name.", "Переход к заметке по имени.", "מעבר לפתק לפי שמו."},
	"k.press":      {"Press the keys", "Нажмите клавиши", "הקישו את המקשים"},
	"pr.crash":     {"Send crash reports", "Отправлять отчёты о сбоях", "שליחת דוחות קריסה"},
	"pr.crash.d":   {"They have no notes in them.", "В них нет заметок.", "אין בהם פתקים."},
	"pr.lock":      {"Lock after", "Блокировать через", "נעילה אחרי"},
	"pr.lock.d":    {"Ask for the password after so long without use; 0 never.", "Спрашивать пароль после бездействия; 0 — никогда.", "בקשת סיסמה אחרי זמן ללא שימוש; 0 לעולם לא."},
	"pr.history":   {"Clear the history on exit", "Очищать историю при выходе", "ניקוי ההיסטוריה ביציאה"},
	"pr.history.d": {"The list of notes opened lately.", "Список недавно открытых заметок.", "רשימת הפתקים שנפתחו לאחרונה."},
	"up.check":     {"Check for updates", "Проверять обновления", "בדיקת עדכונים"},
	"up.check.d":   {"How often Aurora Notes asks for a new version.", "Как часто Aurora Notes проверяет новую версию.", "באיזו תדירות Aurora Notes בודקת אם יש גרסה חדשה."},
	"up.never":     {"Never", "Никогда", "אף פעם"},
	"up.never.d":   {"You check yourself, from the Help menu", "Вы проверяете сами, из меню «Справка»", "אתם בודקים בעצמכם, מתפריט העזרה"},
	"up.daily":     {"Daily", "Ежедневно", "כל יום"},
	"up.daily.d":   {"Once a day, at start", "Раз в день, при запуске", "פעם ביום, בהפעלה"},
	"up.weekly":    {"Weekly", "Еженедельно", "כל שבוע"},
	"up.weekly.d":  {"On Mondays", "По понедельникам", "בימי שני"},
	"up.bg":        {"Download in the background", "Загружать в фоне", "הורדה ברקע"},
	"up.bg.d":      {"The update waits for the next start.", "Обновление установится при следующем запуске.", "העדכון יותקן בהפעלה הבאה."},
	"up.channel":   {"Channel", "Канал", "ערוץ"},
	"up.channel.d": {"Which versions you get.", "Какие версии вы получаете.", "אילו גרסאות תקבלו."},
	"up.stable":    {"Stable", "Стабильный", "יציב"},
	"up.stable.d":  {"Tested for a month", "Проверено за месяц", "נבדק במשך חודש"},
	"up.beta":      {"Beta", "Бета", "בטא"},
	"up.beta.d":    {"New things first, some rough", "Новое раньше, бывают огрехи", "חידושים קודם, לפעמים לא מלוטשים"},
}

// tr is the word of the key in the language
func tr(lang int, key string) string {
	w, ok := words[key]
	if !ok {
		return key
	}
	return w[lang]
}
