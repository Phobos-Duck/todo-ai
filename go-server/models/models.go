package models

// Task описывает задачу пользователя и содержит данные,
// необходимые для её отображения, редактирования и хранения.
type Task struct {
	// ID — уникальный идентификатор задачи в базе данных.
	ID int `json:"id"`

	// TextTask — название задачи.
	TextTask string `json:"text_task"`

	// Comment — дополнительный комментарий к задаче.
	Comment string `json:"comment"`

	// WorkerID — идентификатор назначенного ответственного лица.
	WorkerID int `json:"worker_id"`

	// Time — дата и время выполнения задачи в строковом формате.
	Time string `json:"time"`

	// Status — признак выполнения задачи.
	// true означает, что задача завершена.
	Status bool `json:"status"`

	// UserID — идентификатор пользователя, назначенного ответственным.
	UserID int `json:"user_id"`

	// Language — код языка текста задачи (ru, en или de).
	Language string `json:"language"`
}

// Worker содержит сведения об ответственном лице.
type Worker struct {
	// ID — уникальный идентификатор ответственного лица.
	ID int `json:"id"`

	// Name — имя ответственного лица.
	Name string `json:"name"`
}

// User содержит публичные сведения об учётной записи пользователя.
type User struct {
	// ID — уникальный идентификатор пользователя.
	ID int `json:"id"`

	// Name — имя пользователя.
	Name string `json:"name"`

	// Email — адрес электронной почты пользователя.
	Email string `json:"email"`
}
