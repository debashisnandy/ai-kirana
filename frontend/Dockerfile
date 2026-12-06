# Galla AI frontend — Vite React TS build -> nginx serve
FROM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html tsconfig.json vite.config.ts vitest.config.ts ./
COPY src ./src
COPY public ./public
ARG VITE_API_BASE_URL=http://localhost:8080
ARG VITE_STAGING_API_BASE_URL=
ARG VITE_V4_GATEWAY=
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL \
    VITE_STAGING_API_BASE_URL=$VITE_STAGING_API_BASE_URL \
    VITE_V4_GATEWAY=$VITE_V4_GATEWAY
# Google sign-in (public web settings, baked into the bundle). Empty = sign-in not configured.
ARG VITE_FIREBASE_API_KEY=
ARG VITE_FIREBASE_AUTH_DOMAIN=
ARG VITE_FIREBASE_PROJECT_ID=
ARG VITE_IDENTITY_EMULATOR_URL=
ENV VITE_FIREBASE_API_KEY=$VITE_FIREBASE_API_KEY \
    VITE_FIREBASE_AUTH_DOMAIN=$VITE_FIREBASE_AUTH_DOMAIN \
    VITE_FIREBASE_PROJECT_ID=$VITE_FIREBASE_PROJECT_ID \
    VITE_IDENTITY_EMULATOR_URL=$VITE_IDENTITY_EMULATOR_URL
RUN npm run build

FROM build AS test
CMD ["npm", "test"]

FROM nginx:alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 5173
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:5173/healthz || exit 1
