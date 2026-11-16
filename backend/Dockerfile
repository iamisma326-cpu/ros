# build en dos etapas: el binario final no arrastra el compilador
FROM golang:1.26-alpine AS compilador
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
# CGO_ENABLED=0 da un binario estatico que corre en alpine sin libc
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /servidor ./cmd/servidor

FROM alpine:3.20
# ca-certificates: whatsapp usa wss y necesita validar el certificado
RUN apk add --no-cache ca-certificates tzdata
COPY --from=compilador /servidor /servidor
# las habilidades se leen del disco al arrancar; sin esto el agente arranca
# sin catalogo
COPY backend/habilidades /habilidades
USER nobody
ENTRYPOINT ["/servidor"]
