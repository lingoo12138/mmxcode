import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

/**
 * 拼类名：冲突的后写的赢。
 *
 * shadcn 的组件都把 className 往最后拼，靠的就是这一条。
 */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
