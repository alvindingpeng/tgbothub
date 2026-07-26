# ====== 构建阶段 ======
FROM node:22-alpine AS builder

WORKDIR /app

# Copy package files and scripts first for postinstall
COPY package.json package-lock.json* ./
COPY scripts/ ./scripts/
RUN npm install --legacy-peer-deps

COPY . .

ENV NEXT_TELEMETRY_DISABLED=1
RUN npm run build

# ====== 运行阶段 ======
FROM node:22-alpine

WORKDIR /app

ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1

COPY --from=builder /app/package.json ./
COPY --from=builder /app/node_modules ./node_modules
COPY --from=builder /app/.next ./.next

EXPOSE 3000

CMD ["npm", "start"]
