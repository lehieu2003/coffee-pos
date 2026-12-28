import { QueryClient } from "@tanstack/react-query";

/** Nơi giữ dữ liệu đã tải của một lượt dùng. */
export const createQueryClient = () =>
  new QueryClient({
    defaultOptions: {
      // Phần Go biết có mạng hay không, trình duyệt thì không: quán vẫn chạy khi không có Internet.
      queries: { networkMode: "always", retry: false },
      mutations: { networkMode: "always", retry: false },
    },
  });
