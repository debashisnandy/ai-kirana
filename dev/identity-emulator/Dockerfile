# Firebase Auth emulator for the local stack (execution-plan v3 §3.6). Local only: never deployed.
# It stands in for Identity Platform so "Continue with Google" works offline with fake accounts.
# The backend accepts its unsigned tokens only with IDENTITY_EMULATOR_HOST set, never on Cloud Run.
FROM node:22-alpine
RUN apk add --no-cache openjdk17-jre-headless wget \
 && npm install -g firebase-tools@15.38.1 \
 && adduser -D -u 10001 app
WORKDIR /emulator
COPY firebase.json .firebaserc ./
RUN chown -R app:app /emulator
USER app
EXPOSE 9099
HEALTHCHECK --interval=5s --timeout=3s --retries=20 CMD wget -qO- http://127.0.0.1:9099/ || exit 1
CMD ["firebase", "emulators:start", "--only", "auth", "--project", "demo-galla"]
