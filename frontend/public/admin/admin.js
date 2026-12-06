const form = document.getElementById("login-form");
const username = document.getElementById("username");
const password = document.getElementById("password");
const message = document.getElementById("message");
const submit = document.getElementById("submit");
document.getElementById("year").textContent = String(new Date().getFullYear());
document.getElementById("reveal").addEventListener("click", () => {
  const visible = password.type === "password";
  password.type = visible ? "text" : "password";
  document
    .getElementById("reveal")
    .setAttribute("aria-label", visible ? "Скрыть пароль" : "Показать пароль");
});
form.addEventListener("submit", async (event) => {
  event.preventDefault();
  message.textContent = "";
  if (!username.value.trim() || !password.value) {
    message.textContent = "Введите логин и пароль администратора.";
    return;
  }
  submit.disabled = true;
  submit.querySelector("span").textContent = "Проверяем данные…";
  try {
    const response = await fetch("/api/admin/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "same-origin",
      body: JSON.stringify({
        username: username.value.trim(),
        password: password.value,
      }),
    });
    let data = {};
    try {
      data = await response.json();
    } catch {}
    if (!response.ok)
      throw new Error(data.error || "Не удалось выполнить вход.");
    if (data.redirect) {
      window.location.assign(data.redirect);
      return;
    }
    throw new Error("Сервис авторизации панели вернул некорректный ответ.");
  } catch (error) {
    message.textContent =
      error instanceof Error
        ? error.message
        : "Не удалось подключиться к серверу.";
  } finally {
    submit.disabled = false;
    submit.querySelector("span").textContent = "Войти в админ-панель";
  }
});
