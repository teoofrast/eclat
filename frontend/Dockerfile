FROM node:24-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

# Режим разработки: Vite с hot reload, исходники монтируются томом (compose.dev.yaml).
FROM deps AS dev
EXPOSE 5173
CMD ["npm", "run", "dev"]

FROM deps AS build
COPY . .
RUN npm run build

# Боевой режим: nginx раздаёт статику и проксирует API на бэкенд.
FROM nginx:1-alpine AS prod
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
