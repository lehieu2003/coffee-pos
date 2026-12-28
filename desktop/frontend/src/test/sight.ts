/** Thay IntersectionObserver và object URL, là hai thứ jsdom không có. */
class Sight {
  /** Mọi phần tử đang nằm trong tầm nhìn. */
  visible = true;
  /** Các object URL chưa được trả lại. */
  urls = new Set<string>();
  private watching = new Set<FakeObserver>();
  private last = 0;

  /** Cuộn mọi phần tử vào hoặc ra khỏi tầm nhìn. */
  set(visible: boolean): void {
    this.visible = visible;
    for (const observer of this.watching) observer.tell();
  }

  reset(): void {
    this.visible = true;
    this.urls.clear();
    this.watching.clear();
  }

  add = (observer: FakeObserver) => void this.watching.add(observer);
  remove = (observer: FakeObserver) => void this.watching.delete(observer);

  install(): void {
    globalThis.IntersectionObserver = FakeObserver as unknown as typeof IntersectionObserver;
    URL.createObjectURL = () => {
      const url = `blob:test/${++this.last}`;
      this.urls.add(url);
      return url;
    };
    URL.revokeObjectURL = (url) => void this.urls.delete(url);
  }
}

class FakeObserver {
  constructor(private callback: (entries: { isIntersecting: boolean }[]) => void) {}
  tell = () => this.callback([{ isIntersecting: sight.visible }]);
  observe() {
    sight.add(this);
    this.tell();
  }
  unobserve() {}
  disconnect() {
    sight.remove(this);
  }
}

export const sight = new Sight();
