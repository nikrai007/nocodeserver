import type { DetailedHTMLProps, HTMLAttributes } from "react";

type MaterialElementProps = DetailedHTMLProps<HTMLAttributes<HTMLElement>, HTMLElement> & {
  active?: boolean;
  activeTabIndex?: number;
  elevation?: number | string;
  headline?: string;
  supportingText?: string;
  label?: string;
  value?: string;
  readOnly?: boolean;
  type?:
    | "button"
    | "link"
    | "text"
    | "textfield"
    | "email"
    | "number"
    | "search"
    | "tel"
    | "url"
    | "textarea";
};

declare module "react" {
  namespace JSX {
    interface IntrinsicElements {
      "md-divider": MaterialElementProps;
      "md-elevation": MaterialElementProps;
      "md-filled-button": MaterialElementProps;
      "md-filled-tonal-button": MaterialElementProps;
      "md-icon-button": MaterialElementProps;
      "md-list": MaterialElementProps;
      "md-list-item": MaterialElementProps;
      "md-outlined-text-field": MaterialElementProps;
      "md-primary-tab": MaterialElementProps;
      "md-tabs": MaterialElementProps;
    }
  }
}
