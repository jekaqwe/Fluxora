import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type ClipboardEvent,
  type FormEvent,
} from "react";
import {
  ArrowRight,
  Eye,
  EyeOff,
  LockKeyhole,
  Mail,
  ShieldCheck,
  Sparkles,
  UserRound,
} from "lucide-react";
import logo from "../assets/fluxora-logo.png";
import "./Auth.css";

function Auth({ onLogin }: { onLogin: () => void }) {
  const [isRegister, setIsRegister] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [formData, setFormData] = useState({
    firstName: "",
    lastName: "",
    username: "",
    email: "",
    password: "",
    confirmPassword: "",
  });

  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [verificationOpen, setVerificationOpen] = useState(false);
  const [verificationEmail, setVerificationEmail] = useState("");
  const [verificationCode, setVerificationCode] = useState("");
  const [verificationError, setVerificationError] = useState("");
  const [isVerifying, setIsVerifying] = useState(false);
  const codeInputs = useRef<Array<HTMLInputElement | null>>([]);
  const verificationRequestStarted = useRef(false);

  const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
    const { name, value } = event.target;
    setFormData((prev) => ({ ...prev, [name]: value }));
  };

  const validatePasswords = () => {
    if (formData.password.length < 8)
      return "Пароль должен содержать минимум 8 символов";
    if (formData.password !== formData.confirmPassword)
      return "Пароли не совпадают";
    return "";
  };

  const handleSubmit = async (event?: FormEvent<HTMLFormElement>) => {
    event?.preventDefault();
    if (isSubmitting) return;
    setError("");
    setSuccess("");

    if (!formData.username.trim() || !formData.password) {
      setError("Заполните все поля");
      return;
    }

    if (isRegister) {
      if (
        !formData.firstName.trim() ||
        !formData.lastName.trim() ||
        !formData.email.trim()
      ) {
        setError("Заполните все поля");
        return;
      }
      const passwordError = validatePasswords();
      if (passwordError) {
        setError(passwordError);
        return;
      }
    }

    setIsSubmitting(true);
    try {
      const response = await fetch(
        isRegister ? "/api/register" : "/api/login",
        {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(
            isRegister
              ? {
                  firstName: formData.firstName,
                  lastName: formData.lastName,
                  username: formData.username,
                  email: formData.email,
                  password: formData.password,
                }
              : { identifier: formData.username, password: formData.password },
          ),
        },
      );

      const data = await response.json();
      if (!response.ok) {
        setError(data.error || "Произошла ошибка");
        return;
      }

      if (isRegister) {
        setVerificationEmail(data.email || formData.email.trim().toLowerCase());
        setVerificationCode("");
        setVerificationError("");
        setVerificationOpen(true);
        return;
      }

      setSuccess(data.message || "Вход выполнен");
      onLogin();
    } catch {
      setError("Не удалось подключиться к серверу");
    } finally {
      setIsSubmitting(false);
    }
  };

  useEffect(() => {
    if (verificationOpen)
      window.setTimeout(() => codeInputs.current[0]?.focus(), 50);
  }, [verificationOpen]);

  useEffect(() => {
    if (
      !verificationOpen ||
      !/^\d{6}$/.test(verificationCode) ||
      verificationRequestStarted.current
    )
      return;
    verificationRequestStarted.current = true;
    setIsVerifying(true);
    setVerificationError("");
    fetch("/api/register/verify", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: verificationEmail,
        code: verificationCode,
      }),
    })
      .then(async (response) => {
        const data = await response.json();
        if (!response.ok)
          throw new Error(data.error || "Не удалось проверить код");
        setVerificationOpen(false);
        setIsRegister(false);
        setFormData({
          firstName: "",
          lastName: "",
          username: "",
          email: "",
          password: "",
          confirmPassword: "",
        });
        setVerificationCode("");
        setSuccess("Email подтверждён. Теперь войдите в аккаунт.");
        setError("");
      })
      .catch((err: Error) => {
        setVerificationError(err.message || "Не удалось проверить код");
        setVerificationCode("");
        window.setTimeout(() => codeInputs.current[0]?.focus(), 0);
      })
      .finally(() => {
        verificationRequestStarted.current = false;
        setIsVerifying(false);
      });
  }, [verificationCode, verificationEmail, verificationOpen]);

  const updateVerificationDigit = (index: number, rawValue: string) => {
    const digits = rawValue.replace(/\D/g, "");
    if (!digits) {
      setVerificationCode((current) => {
        const chars = current.padEnd(6, "_").split("");
        chars[index] = "_";
        return chars.join("");
      });
      return;
    }
    const chars = verificationCode.padEnd(6, "_").split("");
    chars[index] = digits.slice(-1);
    setVerificationCode(chars.join(""));
    if (index < 5) codeInputs.current[index + 1]?.focus();
  };

  const handleCodePaste = (event: ClipboardEvent<HTMLDivElement>) => {
    event.preventDefault();
    const digits = event.clipboardData
      .getData("text")
      .replace(/\D/g, "")
      .slice(0, 6);
    if (!digits) return;
    setVerificationCode(digits);
    codeInputs.current[Math.min(digits.length - 1, 5)]?.focus();
  };

  const switchMode = () => {
    setIsRegister((current) => !current);
    setError("");
    setSuccess("");
    setShowPassword(false);
    setShowConfirmPassword(false);
  };

  return (
    <main className="auth-page">
      <div className="auth-orbit auth-orbit--one" />
      <div className="auth-orbit auth-orbit--two" />
      <div className="auth-stars" aria-hidden="true" />

      <header className="auth-topbar">
        <a className="auth-brand" href="/" aria-label="Fluxora">
          <img src={logo} alt="" />
          <span>Fluxora</span>
        </a>
        <div className="auth-top-note">
          <span className="auth-status-dot" /> Ваши финансы под контролем
        </div>
      </header>

      <section className="auth-layout">
        <div className="auth-intro">
          <div className="auth-eyebrow">
            <Sparkles size={14} /> НОВЫЙ УРОВЕНЬ ФИНАНСОВ
          </div>
          <h1>
            Управляй деньгами.
            <br />
            <span>Задавай направление.</span>
          </h1>
          <p className="auth-lead">
            Все счета, цели и финансовые решения в одном пространстве. Спокойно,
            наглядно, под твоим контролем.
          </p>

          <div className="auth-feature-list">
            <div className="auth-feature">
              <span className="auth-feature-icon">
                <LockKeyhole size={18} />
              </span>
              <span>
                <strong>Личное пространство</strong>
                <small>Твои данные доступны только тебе</small>
              </span>
            </div>
            <div className="auth-feature">
              <span className="auth-feature-icon">
                <ChartIcon />
              </span>
              <span>
                <strong>Полная картина финансов</strong>
                <small>Счета, расходы и цели в одном месте</small>
              </span>
            </div>
            <div className="auth-feature">
              <span className="auth-feature-icon">
                <ShieldCheck size={18} />
              </span>
              <span>
                <strong>Контроль без хаоса</strong>
                <small>Принимай решения на основе цифр</small>
              </span>
            </div>
          </div>
          <div className="auth-orbit-caption">
            <span /> FLUXORA FINANCIAL SPACE
          </div>
        </div>

        <section className="auth-card" aria-labelledby="auth-title">
          <div className="auth-card-glow" />
          <div className="auth-card-content">
            <div className="auth-mobile-brand">
              <img src={logo} alt="" />
              <span>Fluxora</span>
            </div>
            <div className="auth-card-heading">
              <span className="auth-card-kicker">
                {isRegister
                  ? "СОЗДАЙ СВОЁ ПРОСТРАНСТВО"
                  : "Рады видеть тебя снова"}
              </span>
              <h2 id="auth-title">
                {isRegister ? "Создать аккаунт" : "С возвращением"}
              </h2>
              <p>
                {isRegister
                  ? "Начни управлять финансами осознанно"
                  : "Войди, чтобы продолжить свой путь"}
              </p>
            </div>

            <div
              className="auth-tabs"
              role="tablist"
              aria-label="Тип авторизации"
            >
              <button
                type="button"
                role="tab"
                aria-selected={!isRegister}
                className={!isRegister ? "is-active" : ""}
                onClick={() => (!isRegister ? undefined : switchMode())}
              >
                Вход
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={isRegister}
                className={isRegister ? "is-active" : ""}
                onClick={() => (isRegister ? undefined : switchMode())}
              >
                Регистрация
              </button>
            </div>

            <form
              className="auth-form"
              onSubmit={(event) => void handleSubmit(event)}
            >
              {isRegister && (
                <div className="auth-field-row">
                  <label className="auth-field">
                    <span>Имя</span>
                    <div className="auth-input-wrap">
                      <UserRound size={17} />
                      <input
                        type="text"
                        name="firstName"
                        value={formData.firstName}
                        onChange={handleChange}
                        placeholder="Ваше имя"
                        autoComplete="given-name"
                      />
                    </div>
                  </label>
                  <label className="auth-field">
                    <span>Фамилия</span>
                    <div className="auth-input-wrap">
                      <UserRound size={17} />
                      <input
                        type="text"
                        name="lastName"
                        value={formData.lastName}
                        onChange={handleChange}
                        placeholder="Ваша фамилия"
                        autoComplete="family-name"
                      />
                    </div>
                  </label>
                </div>
              )}

              <label className="auth-field">
                <span>{isRegister ? "Логин" : "Логин или Email"}</span>
                <div className="auth-input-wrap">
                  <UserRound size={17} />
                  <input
                    type="text"
                    name="username"
                    value={formData.username}
                    onChange={handleChange}
                    placeholder={
                      isRegister
                        ? "Придумайте логин"
                        : "Введите логин или email"
                    }
                    autoComplete="username"
                  />
                </div>
              </label>

              {isRegister && (
                <label className="auth-field">
                  <span>Email</span>
                  <div className="auth-input-wrap">
                    <Mail size={17} />
                    <input
                      type="email"
                      name="email"
                      value={formData.email}
                      onChange={handleChange}
                      placeholder="name@example.com"
                      autoComplete="email"
                    />
                  </div>
                </label>
              )}

              <label className="auth-field">
                <span>Пароль</span>
                <div className="auth-input-wrap">
                  <LockKeyhole size={17} />
                  <input
                    type={showPassword ? "text" : "password"}
                    name="password"
                    value={formData.password}
                    onChange={handleChange}
                    placeholder="Введите пароль"
                    autoComplete={
                      isRegister ? "new-password" : "current-password"
                    }
                  />
                  <button
                    className="auth-password-toggle"
                    type="button"
                    onClick={() => setShowPassword((value) => !value)}
                    aria-label={
                      showPassword ? "Скрыть пароль" : "Показать пароль"
                    }
                  >
                    {showPassword ? <EyeOff size={17} /> : <Eye size={17} />}
                  </button>
                </div>
              </label>

              {isRegister && (
                <label className="auth-field">
                  <span>Повторите пароль</span>
                  <div className="auth-input-wrap">
                    <LockKeyhole size={17} />
                    <input
                      type={showConfirmPassword ? "text" : "password"}
                      name="confirmPassword"
                      value={formData.confirmPassword}
                      onChange={handleChange}
                      placeholder="Повторите пароль"
                      autoComplete="new-password"
                    />
                    <button
                      className="auth-password-toggle"
                      type="button"
                      onClick={() => setShowConfirmPassword((value) => !value)}
                      aria-label={
                        showConfirmPassword
                          ? "Скрыть пароль"
                          : "Показать пароль"
                      }
                    >
                      {showConfirmPassword ? (
                        <EyeOff size={17} />
                      ) : (
                        <Eye size={17} />
                      )}
                    </button>
                  </div>
                </label>
              )}

              {error && (
                <p className="auth-message auth-message--error" role="alert">
                  {error}
                </p>
              )}
              {success && (
                <p className="auth-message auth-message--success" role="status">
                  {success}
                </p>
              )}

              <button
                className="auth-submit"
                type="submit"
                disabled={isSubmitting}
              >
                <span>
                  {isSubmitting
                    ? "Подождите…"
                    : isRegister
                      ? "Создать аккаунт"
                      : "Войти в Fluxora"}
                </span>
                {!isSubmitting && <ArrowRight size={18} />}
              </button>
            </form>

            <p className="auth-switch">
              {isRegister ? "Уже есть аккаунт?" : "Впервые в Fluxora?"}{" "}
              <button type="button" onClick={switchMode}>
                {isRegister ? "Войти" : "Создать аккаунт"}
              </button>
            </p>
            <div className="auth-card-foot">
              <ShieldCheck size={14} /> Защищённое соединение · Ваши данные под
              контролем
            </div>
          </div>
        </section>
      </section>

      <footer className="auth-footer">
        <span>© {new Date().getFullYear()} Fluxora</span>
        <span>Не следуй потоку. Задавай направление.</span>
      </footer>

      {verificationOpen && (
        <div className="auth-modal-backdrop">
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="email-verification-title"
            className="auth-verification"
          >
            <div className="auth-verification-icon">
              <Mail size={23} />
            </div>
            <span className="auth-card-kicker">ПОСЛЕДНИЙ ШАГ</span>
            <h2 id="email-verification-title">Подтвердите email</h2>
            <p>
              Мы отправили шестизначный код на{" "}
              <strong>{verificationEmail}</strong>
            </p>
            <div className="auth-code-inputs" onPaste={handleCodePaste}>
              {Array.from({ length: 6 }, (_, index) => (
                <input
                  key={index}
                  ref={(element) => {
                    codeInputs.current[index] = element;
                  }}
                  type="text"
                  inputMode="numeric"
                  autoComplete={index === 0 ? "one-time-code" : "off"}
                  aria-label={`Цифра ${index + 1}`}
                  maxLength={1}
                  value={
                    verificationCode[index] && verificationCode[index] !== "_"
                      ? verificationCode[index]
                      : ""
                  }
                  disabled={isVerifying}
                  onChange={(event) =>
                    updateVerificationDigit(index, event.target.value)
                  }
                  onKeyDown={(event) => {
                    if (
                      event.key === "Backspace" &&
                      !verificationCode[index] &&
                      index > 0
                    )
                      codeInputs.current[index - 1]?.focus();
                  }}
                />
              ))}
            </div>
            {isVerifying && (
              <p className="auth-verification-status">Проверяем код…</p>
            )}
            {verificationError && (
              <p className="auth-message auth-message--error" role="alert">
                {verificationError}
              </p>
            )}
            <p className="auth-verification-hint">
              Код действует 10 минут. Если письмо не пришло, проверьте папку
              «Спам».
            </p>
            <button
              type="button"
              disabled={isVerifying}
              onClick={() => {
                setVerificationOpen(false);
                setVerificationCode("");
                setVerificationError("");
              }}
              className="auth-cancel"
            >
              Отмена
            </button>
          </div>
        </div>
      )}
    </main>
  );
}

function ChartIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="18"
      height="18"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M4 19V5M4 19h17M8 15l4-4 3 2 5-7" />
    </svg>
  );
}

export default Auth;
