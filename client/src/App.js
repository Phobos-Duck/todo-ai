import React, { useEffect, useMemo, useState } from "react";
import axios from "axios";
import { Check, Pencil, Plus, Languages, Trash2, X, CalendarDays, UserPlus, ListTodo, LogOut, Loader2, User, LockKeyhole } from "lucide-react";
import "./App.css";

const api = axios.create({ baseURL: process.env.REACT_APP_API_URL || "" });
api.interceptors.request.use((config) => {
  const token = localStorage.getItem("taskflow_token");
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});
const languages = [
  { value: "ru", label: "Русский" },
  { value: "en", label: "Английский" },
  { value: "de", label: "Немецкий" },
];
const emptyForm = { text_task: "", comment: "", worker_id: 0, user_id: 0, time: "", language: "ru" };


/**
 * @brief Главный компонент приложения TODO AI.
 *
 * @details Обеспечивает отображение пользовательского интерфейса,
 * управление задачами, регистрацию пользователей, календарь
 * и перевод задач между поддерживаемыми языками.
 *
 * @par Загрузка данных
 * loadData() — загружает задачи и список пользователей с сервера.
 *
 * @par Работа с формами
 * handleChange() — изменяет значения полей формы задачи.
 * handleRegistrationChange() — изменяет поля регистрации.
 *
 * @par Управление задачами
 * saveTask() — создаёт новую задачу или сохраняет изменения.
 * editTask() — заполняет форму данными выбранной задачи.
 * toggleTask() — изменяет статус выполнения задачи.
 * deleteTask() — удаляет задачу после подтверждения.
 *
 * @par Пользователи
 * registerUser() — регистрирует нового пользователя.
 *
 * @par Перевод
 * translateTasks() — выполняет перевод задач.
 *
 * @par Дополнительные операции
 * formatDate() — форматирует дату.
 * userName() — возвращает имя пользователя по идентификатору.
 * calendarGroups — группирует задачи для отображения в календаре.
 */
function App() {
  const [user, setUser] = useState(null);
  const [authReady, setAuthReady] = useState(false);
  const [authMode, setAuthMode] = useState("login");
  const [credentials, setCredentials] = useState({ name: "", email: "", password: "" });
  const [page, setPage] = useState("tasks");
  const [tasks, setTasks] = useState([]);
  const [users, setUsers] = useState([]);
  const [form, setForm] = useState(emptyForm);
  const [editingId, setEditingId] = useState(null);
  const [sourceLanguage, setSourceLanguage] = useState("ru");
  const [targetLanguage, setTargetLanguage] = useState("en");
  const [displayLanguage, setDisplayLanguage] = useState("ru");
  const [busy, setBusy] = useState(false);
  const [translating, setTranslating] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const clearSession = () => { localStorage.removeItem("taskflow_token"); setUser(null); setTasks([]); setUsers([]); };

  const loadData = async (language = displayLanguage) => {
    const [taskResponse, userResponse] = await Promise.all([
      api.get("/api/task", { params: { language } }), api.get("/api/users")
    ]);
    setTasks(taskResponse.data || []); setUsers(userResponse.data || []);
  };

  useEffect(() => {
    const token = localStorage.getItem("taskflow_token");
    if (!token) { setAuthReady(true); return; }
    api.get("/api/me").then(async (response) => {
      setUser(response.data); await loadData("ru");
    }).catch(() => clearSession()).finally(() => setAuthReady(true));
  }, []);


  const handleAuth = async (event) => {
    event.preventDefault(); setBusy(true); setError(""); setMessage("");
    try {
      const endpoint = authMode === "register" ? "/api/register" : "/api/login";
      const payload = authMode === "register" ? credentials : { email: credentials.email, password: credentials.password };
      const response = await api.post(endpoint, payload);
      localStorage.setItem("taskflow_token", response.data.token);
      setUser(response.data.user); setCredentials({ name: "", email: "", password: "" });
      setDisplayLanguage("ru"); setSourceLanguage("ru"); setTargetLanguage("en");
      await loadData("ru"); setPage("tasks");
    } catch (e) { setError(e.response?.data?.error || "Не удалось выполнить операцию."); }
    finally { setBusy(false); }
  };


  const logout = async () => { try { await api.post("/api/logout"); } catch (_) {} clearSession(); setPage("tasks"); setMessage(""); setError(""); };
  const handleChange = (event) => setForm({ ...form, [event.target.name]: event.target.value });
  const handleCredentialChange = (event) => setCredentials({ ...credentials, [event.target.name]: event.target.value });


  const saveTask = async (event) => {
    event.preventDefault(); if (!form.text_task.trim()) { setError("Введите название задачи."); return; }
    setBusy(true); setError("");
    try {
      const task = { ...form, worker_id: Number(form.worker_id), user_id: Number(form.user_id), status: false, language: editingId ? (form.language || displayLanguage) : displayLanguage };
      if (editingId) { await api.put(`/api/task/${editingId}`, task); setMessage("Изменения сохранены."); }
      else { await api.post("/api/task", task); setMessage("Задача добавлена."); }
      setForm(emptyForm); setEditingId(null); await loadData(displayLanguage);
    } catch (e) { setError(e.response?.data?.error || "Не удалось сохранить задачу."); }
    finally { setBusy(false); }
  };


  const editTask = (task) => { setEditingId(task.id); setForm({ text_task: task.text_task || "", comment: task.comment || "", worker_id: task.worker_id || 0, user_id: task.user_id || 0, time: task.time || "", language: task.language || displayLanguage }); setPage("tasks"); window.scrollTo({ top: 0, behavior: "smooth" }); };


  const toggleTask = async (task) => { try { await api.put(`/api/task/${task.id}`, { status: !task.status }); await loadData(displayLanguage); } catch (e) { setError(e.response?.data?.error || "Не удалось изменить статус задачи."); } };


  const deleteTask = async (id) => { if (!window.confirm("Вы действительно хотите удалить задачу?")) return; try { await api.delete(`/api/task/${id}`); setMessage("Задача удалена."); await loadData(displayLanguage); } catch (e) { setError(e.response?.data?.error || "Не удалось удалить задачу."); } };


  const translateTasks = async () => {
    if (sourceLanguage === targetLanguage) { setError("Исходный и целевой языки должны различаться."); return; }
    if (!tasks.length) { setError("Список задач пуст."); return; }
    if (!window.confirm(`Перевести задачи с языка «${languageName(sourceLanguage)}» на «${languageName(targetLanguage)}»? Оригиналы будут сохранены.`)) return;
    setTranslating(true); setBusy(true); setError(""); setMessage("");
    try {
      const response = await api.post("/api/translateTasks", { sourceLanguage, targetLanguage }, { timeout: 610000 });
      setDisplayLanguage(targetLanguage); setSourceLanguage(targetLanguage);
      const nextTarget = targetLanguage === "ru" ? "en" : "ru"; setTargetLanguage(nextTarget);
      await loadData(targetLanguage); setMessage(response.data.message || "Перевод выполнен. Оригинальный текст сохранён.");
    } catch (e) { setError(e.response?.data?.error || "Не удалось выполнить перевод. Проверьте, запущена ли Ollama и загружена ли модель."); }
    finally { setTranslating(false); setBusy(false); }
  };


  const formatDate = (value) => { if (!value) return "Без даты"; const date = new Date(value.length === 10 ? `${value}T00:00:00` : value); if (Number.isNaN(date.getTime())) return value; return new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "2-digit", year: "numeric", ...(value.length > 10 ? { hour: "2-digit", minute: "2-digit" } : {}) }).format(date); };
  const calendarGroups = useMemo(() => { const groups = {}; tasks.forEach((task) => { const key = task.time ? task.time.slice(0, 10) : "Без даты"; if (!groups[key]) groups[key] = []; groups[key].push(task); }); return Object.entries(groups).sort(([a],[b]) => a === "Без даты" ? 1 : b === "Без даты" ? -1 : a.localeCompare(b)); }, [tasks]);
  const userName = (id) => users.find((item) => item.id === id)?.name || "Не назначен";


  function languageName(code) { return languages.find((item) => item.value === code)?.label || code; }

  if (!authReady) return <main className="page"><div className="container auth-loading"><Loader2 className="spin"/> Проверка сессии…</div></main>;
  if (!user) return <main className="page"><div className="container auth-container"><header className="header"><h1>TaskFlow AI</h1><p>Планируйте задачи и переводите их с помощью ИИ</p></header>
    <div className="auth-tabs"><button className={authMode === "login" ? "selected" : ""} onClick={() => {setAuthMode("login");setError("");}}>Вход</button><button className={authMode === "register" ? "selected" : ""} onClick={() => {setAuthMode("register");setError("");}}>Регистрация</button></div>
    <form onSubmit={handleAuth} className="registration-form">
      {authMode === "register" && <label className="field"><span>Имя</span><input name="name" value={credentials.name} onChange={handleCredentialChange} minLength="2" maxLength="80" placeholder="Ваше имя" required/></label>}
      <label className="field"><span>Электронная почта</span><input type="email" name="email" value={credentials.email} onChange={handleCredentialChange} placeholder="name@example.com" required/></label>
      <label className="field"><span>Пароль</span><input type="password" name="password" value={credentials.password} onChange={handleCredentialChange} minLength="6" placeholder="Не менее 6 символов" required/></label>
      <button className="primary-button" type="submit" disabled={busy}>{busy ? <Loader2 className="spin" size={17}/> : authMode === "login" ? <LockKeyhole size={17}/> : <UserPlus size={17}/>} {authMode === "login" ? "Войти" : "Создать аккаунт"}</button>
    </form>
    <p className="auth-note">Для доступа к задачам и календарю необходимо войти или зарегистрироваться.</p>
    {(error || message) && <div className={`notice ${error ? "error" : "success"}`}>{error || message}</div>}
  </div></main>;

  return <main className="page"><div className="container">
    <header className="header"><div className="user-bar"><span><User size={15}/> {user.name}</span><button className="logout-button" onClick={logout}><LogOut size={15}/> Выйти</button></div><h1>Список задач</h1><p>Планируйте дела и переводите задачи на другие языки</p></header>
    <nav className="page-nav"><button className={page === "tasks" ? "selected" : ""} onClick={() => setPage("tasks")}><ListTodo size={16}/> Задачи</button><button className={page === "calendar" ? "selected" : ""} onClick={() => setPage("calendar")}><CalendarDays size={16}/> Календарь</button></nav>
    {page === "tasks" && <>
      <section className="panel translation"><div className="translation-title"><Languages size={19}/><strong>Перевод задач с помощью ИИ</strong></div>
        <div className="language-current">Текущий язык отображения: <strong>{languageName(displayLanguage)}</strong></div>
        <div className="translation-controls"><label><span>С какого языка</span><select value={sourceLanguage} onChange={(e) => { const next = e.target.value; setSourceLanguage(next); if (next === targetLanguage) setTargetLanguage(languages.find((item) => item.value !== next).value); }}>{languages.map((l) => <option key={l.value} value={l.value}>{l.label}</option>)}</select></label><label><span>На какой язык</span><select value={targetLanguage} onChange={(e) => setTargetLanguage(e.target.value)}>{languages.filter((l) => l.value !== sourceLanguage).map((l) => <option key={l.value} value={l.value}>{l.label}</option>)}</select></label><button className="secondary-button" onClick={translateTasks} disabled={busy || !tasks.length}><Languages size={16}/> Перевести</button></div>
        {translating && <div className="translation-progress" role="status"><div className="progress-caption"><Loader2 className="spin" size={16}/> ИИ переводит задачи. Это может занять некоторое время…</div><div className="progress-track"><div className="progress-indeterminate"/></div><small>Названия и комментарии обрабатываются вместе. Не закрывайте страницу.</small></div>}
      </section>
      <section className="panel form-section"><h2>{editingId ? "Редактирование задачи" : "Новая задача"}</h2><form onSubmit={saveTask}>
        <label className="field"><span>Название задачи *</span><input name="text_task" value={form.text_task} onChange={handleChange} placeholder="Введите название задачи" maxLength={240} required/></label>
        <label className="field"><span>Комментарий</span><textarea name="comment" value={form.comment} onChange={handleChange} placeholder="Дополнительная информация" rows="2" maxLength={1000}/></label>
        <div className="form-row"><label className="field"><span>Ответственный</span><select name="user_id" value={form.user_id} onChange={handleChange}><option value={0}>Не назначен</option>{users.map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}</select></label><label className="field"><span>Срок выполнения</span><input type="datetime-local" name="time" value={form.time} onChange={handleChange}/></label></div>
        <div className="form-buttons"><button className="primary-button" type="submit" disabled={busy}><Plus size={17}/>{editingId ? "Сохранить" : "Добавить задачу"}</button>{editingId && <button className="cancel-button" type="button" onClick={() => {setEditingId(null);setForm(emptyForm);}}><X size={16}/> Отмена</button>}</div>
      </form></section>
      <section className="panel tasks-section"><div className="tasks-heading"><h2>Мои задачи</h2><span>{tasks.length} всего</span></div>{tasks.length ? <div className="task-list">{tasks.map((task) => <article className={`task-card ${task.status ? "completed" : ""}`} key={task.id}><button className="complete-button" title={task.status ? "Вернуть в работу" : "Отметить выполненной"} onClick={() => toggleTask(task)}>{task.status ? <Check size={18}/> : <span/>}</button><div className="task-info"><h3>{task.text_task}</h3>{task.comment && <p>{task.comment}</p>}<div className="task-details"><span>Ответственный: {userName(task.user_id)}</span><span>Срок: {formatDate(task.time)}</span><span>Язык: {languageName(task.language)}</span></div></div><div className="task-actions"><button title="Редактировать" onClick={() => editTask(task)}><Pencil size={16}/></button><button title="Удалить" onClick={() => deleteTask(task.id)}><Trash2 size={16}/></button></div></article>)}</div> : <p className="empty-list">Задач пока нет. Добавьте первую задачу выше.</p>}</section>
    </>}
    {page === "calendar" && <section className="panel tasks-section calendar-section"><div className="tasks-heading"><h2>Календарь задач</h2><span>{tasks.length} всего</span></div>{calendarGroups.length ? calendarGroups.map(([date,items]) => <div className="date-group" key={date}><div className="date-heading"><strong>{date === "Без даты" ? date : formatDate(date)}</strong><span>{items.length} задач</span></div><div className="calendar-items">{items.map((task) => <div className={`calendar-item ${task.status ? "completed" : ""}`} key={task.id}><button className="calendar-check" onClick={() => toggleTask(task)}>{task.status ? "✓" : ""}</button><div className="calendar-task-text"><strong>{task.text_task}</strong><span>{task.time ? task.time.slice(11,16) : "Время не указано"} · {languageName(task.language)}</span></div><button className="calendar-edit" onClick={() => editTask(task)}>Изменить</button></div>)}</div></div>) : <p className="empty-list">Пока нет задач для календаря.</p>}</section>}
    {(error || message) && <div className={`notice ${error ? "error" : "success"}`}>{error || message}<button onClick={() => {setError("");setMessage("");}} aria-label="Закрыть"><X size={16}/></button></div>}
    <footer>TaskFlow AI · Локальный ИИ-переводчик</footer>
  </div></main>;
}
export default App;
