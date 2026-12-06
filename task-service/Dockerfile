# Stage 1: Install production dependencies
FROM node:22-alpine AS builder

WORKDIR /app

COPY package.json package-lock.json ./

RUN npm ci --omit=dev

COPY . .

# Stage 2: Minimal runtime
FROM alpine:3.25

RUN apk add --no-cache \
    libstdc++ \
    libgcc \
    ca-certificates && \
    addgroup -S appgroup && \
    adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /usr/local/bin/node /usr/local/bin/node

COPY --from=builder --chown=appuser:appgroup /app /app

ENV NODE_ENV=production

USER appuser

EXPOSE 3000

CMD ["node", "index.js"]
