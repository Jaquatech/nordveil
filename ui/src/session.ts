import { createContext, useContext } from "react";
import type { Account, Role } from "./api";

// The signed-in account and the rules for what each role may do in the screens. Core checks the same rules;
// the screens only hide what the role may not use.

export const SessionContext = createContext<Account>({ username: "", role: "viewer" });

export function useSession(): Account {
  return useContext(SessionContext);
}

// canBuild: reports and dashboards can be created, changed and deleted.
export function canBuild(role: Role): boolean {
  return role === "admin" || role === "reporter";
}

// isAdmin: APIs, tokens, records and users.
export function isAdmin(role: Role): boolean {
  return role === "admin";
}
