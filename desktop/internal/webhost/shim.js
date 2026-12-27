// Thay cho window.mygo mà MyGo chèn vào trang. Chỉ có khi chạy bằng webhost.
{
  const listeners = new Map();
  const callWith = async (method, args, { signal } = {}) => {
    const response = await fetch("/webhost/call", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ method, args }),
      signal,
    });
    if (!response.ok) {
      throw Object.assign(new Error((await response.text()).trim()), { name: "CallError", method });
    }
    return response.json();
  };
  const on = (name, listener) => {
    if (!listeners.has(name)) listeners.set(name, new Set());
    listeners.get(name).add(listener);
    return () => listeners.get(name).delete(listener);
  };
  window.mygo = { platform: "linux", callWith, call: (method, ...args) => callWith(method, args), on };

  new EventSource("/webhost/events").onmessage = ({ data }) => {
    const { name, payload } = JSON.parse(data);
    for (const listener of listeners.get(name) ?? []) listener(payload);
  };

  // Trình duyệt thường không có scheme pos.
  const realFetch = window.fetch;
  window.fetch = (input, init) =>
    realFetch(typeof input === "string" ? input.replace(/^pos:\/\/localhost\//, "/pos/") : input, init);
}
