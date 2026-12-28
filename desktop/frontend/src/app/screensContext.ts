import { createContext } from "react";
import type { Screen } from "@/platform/screen";

export const Screens = createContext<Screen[]>([]);
