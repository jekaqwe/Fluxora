import { useEffect, useRef, useState, type ChangeEvent, type ClipboardEvent } from "react";

function Auth({ onLogin }: { onLogin: () => void }) {
  const [isRegister, setIsRegister] = useState(false);
  // Данные пользователя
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
  const [verificationOpen, setVerificationOpen] = useState(false);
  const [verificationEmail, setVerificationEmail] = useState("");
  const [verificationCode, setVerificationCode] = useState("");
  const [verificationError, setVerificationError] = useState("");
  const [isVerifying, setIsVerifying] = useState(false);
  const codeInputs = useRef<Array<HTMLInputElement | null>>([]);
  const verificationRequestStarted = useRef(false);

  // Обработка изменений полей
  const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
    const { name, value } = event.target;

    setFormData((prev) => ({
      ...prev,
      [name]: value,
    }));
  };

  // Проверка паролей
  const validatePasswords = () => {
    if (formData.password.length < 8) {
      return "Пароль должен содержать минимум 8 символов";
    }
    if (formData.password !== formData.confirmPassword) {
      return "Пароли не совпадают";
    }
    return "";
  };

  // Обработка нажатия кнопки
  const handleSubmit = async () => {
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

    try {
      const url = isRegister ? "/api/register" : "/api/login";

      // Отправляем запрос
      const response = await fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        body: JSON.stringify(
          isRegister
            ? {
                firstName: formData.firstName,
                lastName: formData.lastName,
                username: formData.username,
                email: formData.email,
                password: formData.password,
              }
            : {
                identifier: formData.username,
                password: formData.password,
              },
        ),
      });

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

      setSuccess(data.message);
      onLogin();
    } catch {
      setError("Не удалось подключиться к серверу");
    }
  };
  useEffect(() => {
    if (verificationOpen) window.setTimeout(() => codeInputs.current[0]?.focus(), 50);
  }, [verificationOpen]);

  useEffect(() => {
    if (!verificationOpen || !/^\d{6}$/.test(verificationCode) || verificationRequestStarted.current) return;
    verificationRequestStarted.current = true;
    setIsVerifying(true);
    setVerificationError("");
    fetch("/api/register/verify", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: verificationEmail, code: verificationCode }),
    })
      .then(async (response) => {
        const data = await response.json();
        if (!response.ok) throw new Error(data.error || "Не удалось проверить код");
        setVerificationOpen(false);
        setIsRegister(false);
        setFormData({ firstName: "", lastName: "", username: "", email: "", password: "", confirmPassword: "" });
        setVerificationCode("");
        setSuccess("Email подтверждён. Теперь войдите в аккаунт.");
        setError("");
      })
      .catch((err: Error) => {
        setVerificationError(err.message || "Не удалось проверить код");
        setVerificationCode("");
        window.setTimeout(() => codeInputs.current[0]?.focus(), 0);
      })
      .finally(() => { verificationRequestStarted.current = false; setIsVerifying(false); });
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
    const digits = event.clipboardData.getData("text").replace(/\D/g, "").slice(0, 6);
    if (!digits) return;
    setVerificationCode(digits);
    codeInputs.current[Math.min(digits.length - 1, 5)]?.focus();
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[#100B1D]">
      {/* Карточка авторизации */}
      <div className="w-full max-w-md rounded-3xl border border-white/10 bg-[#1B1429] p-10">
        {/* Логотип и название */}
        <div className="mb-8 text-center">
          <h1 className="text-4xl font-bold text-white">Fluxora</h1>

          <p className="mt-3 text-gray-400">FLUXORA · Не следуй потоку. Задавай направление.</p>
        </div>

        {/* Форма входа */}
        <div className="flex flex-col gap-5">
          {isRegister && (
            <div>
              <label className="mb-2 block text-sm text-gray-300">Имя</label>
              <input
                type="text"
                name="firstName"
                value={formData.firstName}
                onChange={handleChange}
                placeholder="Введите ваше имя"
                className="w-full rounded-xl border border-white/10 bg-[#100B1D] px-4 py-3 text-white outline-none transition focus:border-[#853CF5]"
              />
            </div>
          )}

          {isRegister && (
            <div>
              <label className="mb-2 block text-sm text-gray-300">
                Фамилия
              </label>
              <input
                type="text"
                name="lastName"
                value={formData.lastName}
                onChange={handleChange}
                placeholder="Введите вашу фамилию"
                className="w-full rounded-xl border border-white/10 bg-[#100B1D] px-4 py-3 text-white outline-none transition focus:border-[#853CF5]"
              />
            </div>
          )}
          <div>
            <label className="mb-2 block text-sm text-gray-300">
              {isRegister ? "Логин" : "Логин или Email"}
            </label>
            <input
              type="text"
              name="username"
              value={formData.username}
              onChange={handleChange}
              placeholder={
                isRegister ? "Придумайте логин" : "Введите логин или email"
              }
              className="w-full rounded-xl border border-white/10 bg-[#100B1D] px-4 py-3 text-white outline-none transition focus:border-[#853CF5]"
            />
          </div>

          {isRegister && (
            <div>
              <label className="mb-2 block text-sm text-gray-300">Email</label>
              <input
                type="email"
                name="email"
                value={formData.email}
                onChange={handleChange}
                placeholder="Введите email"
                className="w-full rounded-xl border border-white/10 bg-[#100B1D] px-4 py-3 text-white outline-none transition focus:border-[#853CF5]"
              />
            </div>
          )}

          <div>
            <label className="mb-2 block text-sm text-gray-300">Пароль</label>
            <input
              type="password"
              name="password"
              value={formData.password}
              onChange={handleChange}
              placeholder="Введите пароль"
              className="w-full rounded-xl border border-white/10 bg-[#100B1D] px-4 py-3 text-white outline-none transition focus:border-[#853CF5]"
            />
          </div>

          {isRegister && (
            <div>
              <label className="mb-2 block text-sm text-gray-300">
                Повторите пароль
              </label>
              <input
                type="password"
                name="confirmPassword"
                value={formData.confirmPassword}
                onChange={handleChange}
                placeholder="Повторите пароль"
                className="w-full rounded-xl border border-white/10 bg-[#100B1D] px-4 py-3 text-white outline-none transition focus:border-[#853CF5]"
              />
            </div>
          )}

          <button
            onClick={handleSubmit}
            className="mt-2 rounded-xl bg-[#853CF5] py-3 font-medium text-white transition hover:bg-[#7130D6]"
          >
            {isRegister ? "Зарегистрироваться" : "Войти"}
          </button>
        </div>

        {error && (
          <p className="mt-4 text-center text-sm text-red-400">{error}</p>
        )}
        {success && (
          <p className="mt-4 text-center text-sm text-green-400">{success}</p>
        )}

        {/* Переключение на регистрацию */}
        <p className="mt-7 text-center text-sm text-gray-400">
          {isRegister ? "Уже есть аккаунт?" : "Нет аккаунта?"}{" "}
          <button
            onClick={() => {
              setIsRegister(!isRegister);
              setError("");
              setSuccess("");
            }}
            className="font-medium text-[#A875FF] hover:text-white"
          >
            {isRegister ? "Войти" : "Зарегистрироваться"}
          </button>
        </p>
      </div>

      {verificationOpen && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/70 p-4">
          <div role="dialog" aria-modal="true" aria-labelledby="email-verification-title" className="w-full max-w-md rounded-3xl border border-white/10 bg-[#1B1429] p-7 text-white shadow-2xl sm:p-9">
            <h2 id="email-verification-title" className="text-center text-2xl font-bold">Подтвердите email</h2>
            <p className="mt-3 text-center text-sm leading-6 text-gray-400">
              Мы отправили шестизначный код на <span className="font-medium text-white">{verificationEmail}</span>
            </p>
            <div className="mt-7 flex justify-center gap-2 sm:gap-3" onPaste={handleCodePaste}>
              {Array.from({ length: 6 }, (_, index) => (
                <input
                  key={index}
                  ref={(element) => { codeInputs.current[index] = element; }}
                  type="text"
                  inputMode="numeric"
                  autoComplete={index === 0 ? "one-time-code" : "off"}
                  aria-label={`Цифра ${index + 1}`}
                  maxLength={1}
                  value={verificationCode[index] && verificationCode[index] !== "_" ? verificationCode[index] : ""}
                  disabled={isVerifying}
                  onChange={(event) => updateVerificationDigit(index, event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === "Backspace" && !verificationCode[index] && index > 0) codeInputs.current[index - 1]?.focus();
                  }}
                  className="h-12 w-10 rounded-xl border border-white/15 bg-[#100B1D] text-center text-xl font-semibold text-white outline-none transition focus:border-[#A875FF] focus:ring-2 focus:ring-[#853CF5]/30 disabled:opacity-60 sm:h-14 sm:w-12"
                />
              ))}
            </div>
            {isVerifying && <p className="mt-5 text-center text-sm text-gray-300">Проверяем код…</p>}
            {verificationError && <p role="alert" className="mt-5 text-center text-sm text-red-400">{verificationError}</p>}
            <p className="mt-5 text-center text-xs text-gray-500">Код действует 10 минут. Если письмо не пришло, проверьте папку «Спам».</p>
            <button type="button" disabled={isVerifying} onClick={() => { setVerificationOpen(false); setVerificationCode(""); setVerificationError(""); }} className="mt-7 w-full rounded-xl border border-white/10 py-3 text-sm font-medium text-gray-300 transition hover:bg-white/5 disabled:opacity-50">Отмена</button>
          </div>
        </div>
      )}
    </div>
  );
}
export default Auth;
