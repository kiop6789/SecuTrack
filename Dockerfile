# SecuTrack — Dockerfile multi-stage.
#
#   docker build -t secutrack .
#   docker run -p 8080:8080 -v secutrack-data:/data secutrack
#
# La base SQLite vit dans /data (volume) : les incidents survivent au
# remplacement du conteneur.

# ---------- Étape 1 : compilation ----------
FROM golang:1.22-alpine AS build
WORKDIR /src

# Les dépendances d'abord : cette couche reste en cache tant que go.mod/go.sum
# ne changent pas.
COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
# CGO_ENABLED=0 : binaire statique (le pilote SQLite modernc est en Go pur).
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/secutrack .

# ---------- Étape 2 : image finale minimale ----------
FROM alpine:3.20
WORKDIR /app

# Utilisateur non root ; /data est le volume de la base.
RUN adduser -D -u 10001 app && mkdir -p /data && chown -R app:app /data

COPY --from=build /out/secutrack /app/secutrack
COPY frontend /app/frontend

USER app
ENV PORT=8080 \
    DB_PATH=/data/secutrack.db \
    FRONTEND_DIR=/app/frontend

EXPOSE 8080
VOLUME ["/data"]

# /login.html est public : 200 quand le serveur est prêt.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/login.html > /dev/null || exit 1

ENTRYPOINT ["/app/secutrack"]
