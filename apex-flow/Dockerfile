# 1. Этап сборки (Builder)
# Используем официальный образ Go
FROM golang:1.24-alpine AS builder

# Устанавливаем рабочую папку внутри контейнера
WORKDIR /app

# Копируем файлы зависимостей
COPY go.mod go.sum ./
# Скачиваем библиотеки
RUN go mod download

# Копируем весь исходный код
COPY . .

# Собираем бинарный файл
# CGO_ENABLED=0 делает файл полностью статическим (работает везде)
RUN CGO_ENABLED=0 GOOS=linux go build -o apex-server ./cmd/server.go

# 2. Финальный этап (Runner)
# Берем супер-легкий образ Alpine Linux (весит 5 Мб)
FROM alpine:latest

WORKDIR /root/

# Копируем скомпилированный файл из первого этапа
COPY --from=builder /app/apex-server .
# Копируем папку frontend, чтобы сервер мог отдавать HTML
COPY --from=builder /app/frontend ./frontend

# Открываем порт
EXPOSE 8080

# Команда запуска
CMD ["./apex-server"]