export enum Kind { Small = 1, Big = 2 }

export function format(s: string): string {
  return (s as string).trim().toUpperCase();
}

export const VERSION = "1.0.0";
