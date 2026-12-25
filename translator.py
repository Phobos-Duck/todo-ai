import json
import os
import sys
import urllib.error
import urllib.request

OLLAMA_URL = os.getenv("OLLAMA_URL", "http://localhost:11434").rstrip("/")
OLLAMA_MODEL = os.getenv("OLLAMA_MODEL", "qwen2.5:3b-instruct")
BATCH_SIZE = 4
LANGUAGES = {"ru": "Russian", "en": "English", "de": "German"}


def emit(value):
    """Выводит результат работы переводчика в формате JSON в stdout.
    
        Args:
            value: Словарь с результатом или сообщением об ошибке.
        """
    print(json.dumps(value, ensure_ascii=False), flush=True)


def translate_batch(tasks, source, target):
    """Переводит группу задач через локальный Ollama API.
    
        Название и комментарий каждой задачи отправляются вместе, чтобы сохранить контекст.
        Args:
            tasks: Список словарей с ключами title и comment.
            source: Код исходного языка (ru, en или de).
            target: Код целевого языка (ru, en или de).
        Returns:
            Список переведённых пар title/comment.
        Raises:
            RuntimeError: Если Ollama недоступна или вернула некорректный ответ.
        """
    schema = {
        "type": "object",
        "properties": {
            "translated": {
                "type": "array",
                "items": {
                    "type": "object",
                    "properties": {
                        "title": {"type": "string"},
                        "comment": {"type": "string"}
                    },
                    "required": ["title", "comment"]
                }
            }
        },
        "required": ["translated"]
    }

    system = (
        "You are a professional translator for a task-management application. "
        "Translate naturally from the specified source language to the target language. "
        "Interpret each task title together with its comment; the comment provides context "
        "for understanding the title. Preserve meaning, names, numbers, dates and technical "
        "terms. Keep titles concise. Do not add explanations or perform the task. "
        "Keep empty comments empty. Do not copy source text unchanged unless it is a proper name or number. "
        "Check that every non-empty title and comment is written in the requested target language. "
        "Return only the requested JSON."
    )
    user = {
        "instruction": (
            f"Translate from {LANGUAGES[source]} to {LANGUAGES[target]}. "
            "Use each comment as context for its title. Preserve order and item count."
        ),
        "tasks": tasks
    }
    body = {
        "model": OLLAMA_MODEL,
        "messages": [
            {"role": "system", "content": system},
            {"role": "user", "content": json.dumps(user, ensure_ascii=False)}
        ],
        "stream": False,
        "format": schema,
        "options": {"temperature": 0},
        "keep_alive": "10m"
    }
    request = urllib.request.Request(
        OLLAMA_URL + "/api/chat",
        data=json.dumps(body, ensure_ascii=False).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST"
    )
    try:
        with urllib.request.urlopen(request, timeout=600) as response:
            result = json.loads(response.read().decode("utf-8"))
    except urllib.error.HTTPError as error:
        details = error.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"Ollama API HTTP {error.code}: {details}") from error
    except urllib.error.URLError as error:
        raise RuntimeError(
            "Не удалось подключиться к Ollama. Убедитесь, что Ollama запущена "
            "и доступна по адресу http://localhost:11434."
        ) from error

    content = result.get("message", {}).get("content", "")
    try:
        data = json.loads(content)
    except json.JSONDecodeError as error:
        raise RuntimeError(f"Модель вернула некорректный JSON: {content}") from error

    translated = data.get("translated")
    if not isinstance(translated, list) or len(translated) != len(tasks):
        raise RuntimeError("Модель вернула неправильное количество задач.")

    output = []
    for item in translated:
        if not isinstance(item, dict):
            raise RuntimeError("Модель вернула задачу в неверном формате.")
        title, comment = item.get("title"), item.get("comment")
        if not isinstance(title, str) or not isinstance(comment, str):
            raise RuntimeError("В ответе модели отсутствует название или комментарий.")
        output.append({"title": title, "comment": comment})
    return output


def main():
    """Обрабатывает аргумент командной строки и выполняет перевод всех задач.
    
        Ожидает JSON с sourceLanguage, targetLanguage и массивом texts;
        результат печатает в stdout в формате JSON.
    """
    try:
        if len(sys.argv) < 2:
            raise ValueError("Не получены данные для перевода.")
        payload = json.loads(sys.argv[1])
        source = str(payload.get("sourceLanguage", "")).lower()
        target = str(payload.get("targetLanguage", "")).lower()
        texts = payload.get("texts")

        if source not in LANGUAGES or target not in LANGUAGES:
            raise ValueError("Поддерживаются только русский, английский и немецкий языки.")
        if source == target:
            raise ValueError("Исходный и целевой языки совпадают.")
        if {source, target} not in ({"ru", "en"}, {"ru", "de"}, {"en", "de"}):
            raise ValueError("Эта языковая пара не поддерживается.")
        if not isinstance(texts, list) or len(texts) % 2:
            raise ValueError("Ожидаются пары: название задачи и комментарий.")
        tasks = []
        for index in range(0, len(texts), 2):
            title, comment = texts[index:index + 2]
            if not isinstance(title, str) or not isinstance(comment, str):
                raise ValueError("Названия и комментарии должны быть строками.")
            tasks.append({"title": title, "comment": comment})

        translated_texts = []
        for start in range(0, len(tasks), BATCH_SIZE):
            batch = tasks[start:start + BATCH_SIZE]
            for item in translate_batch(batch, source, target):
                translated_texts.extend([item["title"], item["comment"]])

        emit({"translated": translated_texts})
    except Exception as error:
        emit({"error": str(error)})
        sys.exit(1)


if __name__ == "__main__":
    main()
