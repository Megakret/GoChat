FROM golang:1.25.3
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /goChat /app/cmd/server/main.go
EXPOSE 8080
CMD ["/goChat"]
