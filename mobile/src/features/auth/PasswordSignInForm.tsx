import React, { useRef, useState } from "react";
import { Platform, View } from "react-native";
import { Button } from "../../components/ui/Button";
import { Field, Input } from "../../components/ui/Field";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius, space, tap } from "../../design/tokens";
import { useLanguage } from "../../lib/i18n";

interface Props {
  loading: boolean;
  disabled: boolean;
  onSubmit: (email: string, password: string) => void;
}

export function PasswordSignInForm(props: Props): React.JSX.Element {
  return Platform.OS === "web" ? (
    <WebPasswordForm {...props} />
  ) : (
    <NativePasswordForm {...props} />
  );
}

function NativePasswordForm({
  loading,
  disabled,
  onSubmit,
}: Props): React.JSX.Element {
  const { t } = useLanguage();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const emailInput = useRef<React.ComponentRef<typeof Input>>(null);
  const passwordInput = useRef<React.ComponentRef<typeof Input>>(null);
  const [missing, setMissing] = useState<"email" | "password" | null>(null);

  function submit(): void {
    if (loading || disabled) return;
    if (!email.trim()) {
      setMissing("email");
      emailInput.current?.focus();
      return;
    }
    if (!password) {
      setMissing("password");
      passwordInput.current?.focus();
      return;
    }
    onSubmit(email.trim(), password);
  }

  return (
    <View style={{ gap: space[3] }}>
      <Field
        label={t("login.email")}
        error={missing === "email" ? t("register.required") : undefined}
      >
        <Input
          ref={emailInput}
          testID="login-email"
          accessibilityLabel={t("login.email")}
          autoComplete="username"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          inputMode="email"
          enterKeyHint="next"
          submitBehavior="submit"
          onSubmitEditing={() => passwordInput.current?.focus()}
          editable={!loading && !disabled}
          invalid={missing === "email"}
          value={email}
          onChangeText={(value) => {
            setEmail(value);
            if (missing === "email" && value.trim()) setMissing(null);
          }}
        />
      </Field>
      <Field
        label={t("login.password")}
        error={missing === "password" ? t("register.required") : undefined}
      >
        <Input
          ref={passwordInput}
          testID="login-password"
          accessibilityLabel={t("login.password")}
          autoComplete="current-password"
          autoCapitalize="none"
          autoCorrect={false}
          secureTextEntry
          enterKeyHint="go"
          onSubmitEditing={submit}
          editable={!loading && !disabled}
          invalid={missing === "password"}
          value={password}
          onChangeText={(value) => {
            setPassword(value);
            if (missing === "password" && value) setMissing(null);
          }}
        />
      </Field>
      <Button
        testID="login-password-submit"
        label={t("login.emailSignIn")}
        block
        loading={loading}
        disabled={disabled}
        onPress={submit}
      />
    </View>
  );
}

const fieldStyle: React.CSSProperties = {
  display: "grid",
  gap: space[1],
  fontFamily: font("body", 700),
  fontSize: fs[14],
  color: color.text,
};

const inputStyle: React.CSSProperties = {
  minHeight: tap.min,
  width: "100%",
  boxSizing: "border-box",
  paddingInline: space[3],
  backgroundColor: color.surfaceRaised,
  border: `${border.w}px solid ${color.border}`,
  borderRadius: radius.md,
  fontFamily: font("body", 500),
  fontSize: "max(1rem, 1em)",
  color: color.text,
};

function WebPasswordForm({
  loading,
  disabled,
  onSubmit,
}: Props): React.JSX.Element {
  const { t } = useLanguage();
  const busy = loading || disabled;

  function submit(event: React.SubmitEvent<HTMLFormElement>): void {
    event.preventDefault();
    if (busy) return;
    const data = new FormData(event.currentTarget);
    const email = String(data.get("email") ?? "").trim();
    const password = String(data.get("password") ?? "");
    if (email && password) onSubmit(email, password);
  }

  return (
    <form
      method="post"
      onSubmit={submit}
      aria-label={t("login.emailSignIn")}
      aria-busy={loading}
      style={{ display: "grid", gap: space[3] }}
    >
      <label style={fieldStyle} htmlFor="login-email">
        {t("login.email")}
        <input
          id="login-email"
          name="email"
          type="email"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          required
          readOnly={busy}
          style={inputStyle}
        />
      </label>
      <label style={fieldStyle} htmlFor="login-password">
        {t("login.password")}
        <input
          id="login-password"
          name="password"
          type="password"
          autoComplete="current-password"
          enterKeyHint="go"
          required
          readOnly={busy}
          style={inputStyle}
        />
      </label>
      <button
        type="submit"
        disabled={busy}
        style={{
          minHeight: tap.min,
          padding: `${space[1]}px ${space[5]}px`,
          backgroundColor: color.highlight,
          border: `${border.w}px solid ${color.border}`,
          borderRadius: radius.md,
          color: color.text,
          fontFamily: font("body", 800),
          fontSize: fs[15],
          cursor: busy ? "default" : "pointer",
          opacity: busy ? 0.6 : 1,
          ...hardShadow("md"),
        }}
      >
        {t(loading ? "login.signingIn" : "login.emailSignIn")}
      </button>
    </form>
  );
}
