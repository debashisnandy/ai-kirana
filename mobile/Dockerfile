# Galla mobile app — Expo SDK, Node 24. Targets: test (jest+lint+tsc), web (expo export).
FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
# postinstall applies patches/ (expo-audio Android Opus encoder).
COPY patches ./patches
RUN npm ci
COPY . .

FROM build AS test
CMD ["sh", "-c", "npm test -- --coverage && npm run lint && npm run typecheck"]

FROM build AS web
RUN npx expo export -p web
CMD ["npx", "expo", "export", "-p", "web"]
