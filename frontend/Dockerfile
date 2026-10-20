# ==============================================================================
# Invostar Frontend — Multi-Stage Production Dockerfile (Nuxt 3 SSR)
# ==============================================================================

# Build Stage
FROM node:20-alpine AS builder

WORKDIR /app

# Install build dependencies
COPY package.json package-lock.json* ./
RUN npm ci

# Copy frontend source files
COPY . .

# Build Nuxt 3 application for production (Nitro node-server)
ENV NODE_ENV=production
RUN npm run build

# ==============================================================================
# Production Runtime Stage
# ==============================================================================
FROM node:20-alpine AS runner

WORKDIR /app

ENV NODE_ENV=production
ENV PORT=3000
ENV HOST=0.0.0.0

# Install curl for container health check
RUN apk add --no-cache curl

# Create non-root node user configuration
USER node

# Copy built artifacts from builder stage
COPY --chown=node:node --from=builder /app/.output ./.output

EXPOSE 3000

HEALTHCHECK --interval=15s --timeout=5s --retries=3 --start-period=5s \
    CMD curl -f http://localhost:3000/ || exit 1

CMD ["node", ".output/server/index.mjs"]
