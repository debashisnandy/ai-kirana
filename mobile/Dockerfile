# Galla mobile app — Expo SDK, Node 24. Targets: test (jest+lint+tsc), web (expo export),
# serve (the web export behind nginx: the mobile-web Deployment on GKE, deploy/k8s/base).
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
# Public settings baked into the bundle at export (app.config.ts reads them once). Empty = the
# local defaults (backend on the page host, no cloud sign-in). Never secrets.
ARG EXPO_PUBLIC_API_URL=
ARG EXPO_PUBLIC_STAGING_API_URL=
ARG EXPO_PUBLIC_GALLA_API_URL=
ARG EXPO_PUBLIC_FIREBASE_API_KEY=
ARG EXPO_PUBLIC_FIREBASE_AUTH_DOMAIN=
ARG EXPO_PUBLIC_FIREBASE_PROJECT_ID=
ENV EXPO_PUBLIC_API_URL=$EXPO_PUBLIC_API_URL \
    EXPO_PUBLIC_STAGING_API_URL=$EXPO_PUBLIC_STAGING_API_URL \
    EXPO_PUBLIC_GALLA_API_URL=$EXPO_PUBLIC_GALLA_API_URL \
    EXPO_PUBLIC_FIREBASE_API_KEY=$EXPO_PUBLIC_FIREBASE_API_KEY \
    EXPO_PUBLIC_FIREBASE_AUTH_DOMAIN=$EXPO_PUBLIC_FIREBASE_AUTH_DOMAIN \
    EXPO_PUBLIC_FIREBASE_PROJECT_ID=$EXPO_PUBLIC_FIREBASE_PROJECT_ID
RUN npx expo export -p web
CMD ["npx", "expo", "export", "-p", "web"]

FROM nginx:alpine AS serve
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web /app/dist /usr/share/nginx/html
EXPOSE 5173
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:5173/healthz || exit 1
