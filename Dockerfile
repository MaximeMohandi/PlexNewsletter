FROM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web .
RUN npm run build

FROM golang:1.27-alpine AS app
WORKDIR /src
COPY go.mod *.go ./
COPY internal internal
COPY --from=web /web/dist web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /mediahub . && mkdir /data

FROM scratch
COPY --from=app /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=app /mediahub /mediahub
COPY --from=app --chown=1000:1000 /data /data
USER 1000:1000
ENV DATA_DIR=/data
VOLUME /data
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=4s CMD ["/mediahub", "health"]
ENTRYPOINT ["/mediahub"]
