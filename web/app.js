const byId = (id) => document.getElementById(id);
const form = byId("booking-form");
const dateInput = byId("date");
const message = byId("message");
const submitButton = form.querySelector("button[type=submit]");

let latestSlotRequest = 0;

async function api(path, options) {
  const response = await fetch(`/api${path}`, options);
  const body = response.status === 204 ? null : await response.json();
  if (!response.ok) throw new Error(body.error);
  return body;
}

/** Add a radio button that looks like a button. */
function addChoice(parent, name, value, text, note = "") {
  const label = document.createElement("label");
  label.className = "choice";
  const input = Object.assign(document.createElement("input"), { type: "radio", name, value, required: true });
  const title = document.createElement("span");
  title.textContent = text;
  label.append(input, title);
  if (note) {
    const small = document.createElement("small");
    small.textContent = note;
    label.append(small);
  }
  parent.append(label);
  return input;
}

async function showTimes() {
  const request = ++latestSlotRequest;
  const times = byId("times");
  const query = new URLSearchParams({ service: form.elements.service.value, date: dateInput.value });
  try {
    const { times: free } = await api(`/slots?${query}`);
    // A slower answer for an earlier choice must not replace this one.
    if (request !== latestSlotRequest) return;
    times.replaceChildren();
    free.forEach((time) => addChoice(times, "time", time, time));
    if (free.length === 0) times.textContent = "No free times on this day. Please pick another date.";
  } catch (error) {
    if (request === latestSlotRequest) times.textContent = error.message;
  }
}

function chosenServiceName() {
  return form.querySelector("input[name=service]:checked + span").textContent;
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  message.textContent = "";
  submitButton.disabled = true;
  try {
    const booking = await api("/bookings", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        serviceId: form.elements.service.value,
        date: dateInput.value,
        time: form.elements.time?.value ?? "",
        customer: byId("customer").value,
        phone: byId("phone").value,
      }),
    });
    byId("summary").textContent = `${chosenServiceName()} on ${booking.date} at ${booking.time}`;
    byId("code").textContent = booking.code;
    byId("cancel-message").textContent = "";
    byId("cancel").hidden = false;
    form.hidden = true;
    byId("done").hidden = false;
    byId("done").querySelector("h2").focus();
  } catch (error) {
    message.textContent = error.message;
    await showTimes();
  } finally {
    submitButton.disabled = false;
  }
});

byId("cancel").addEventListener("click", async () => {
  try {
    await api(`/bookings/${byId("code").textContent}`, { method: "DELETE" });
    byId("cancel").hidden = true;
    byId("cancel-message").textContent = "This booking is cancelled.";
  } catch (error) {
    byId("cancel-message").textContent = error.message;
  }
});

byId("again").addEventListener("click", async () => {
  byId("done").hidden = true;
  form.hidden = false;
  await showTimes();
});

async function start() {
  try {
    const { services, firstDate, lastDate } = await api("/services");
    services.forEach(({ id, name, minutes }, index) => {
      addChoice(byId("services"), "service", id, name, `${minutes} min`).checked = index === 0;
    });
    Object.assign(dateInput, { min: firstDate, max: lastDate, value: firstDate });
    byId("services").addEventListener("change", showTimes);
    dateInput.addEventListener("change", showTimes);
    await showTimes();
  } catch (error) {
    message.textContent = error.message;
  }
}

start();
