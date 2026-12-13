import { Field, FieldError, FieldLabel } from '@omni/ui/components/field';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@omni/ui/components/select';

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectFieldProps {
  id: string;
  label: string;
  options: readonly SelectOption[];
  /** Controlled value; an empty string shows the placeholder. */
  value?: string;
  /** Uncontrolled initial value. */
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  /** Submitted with the form (FormData) under this name. */
  name?: string;
  placeholder?: string;
  disabled?: boolean;
  /** Message shown under the select and linked with aria-describedby. */
  error?: string;
}

/** Labelled shadcn select (Radix), associated like TextField. Options come as data, not children. */
export function SelectField({ id, label, options, error, placeholder, ...select }: SelectFieldProps) {
  const errorId = error ? `${id}-error` : undefined;
  return (
    <Field data-invalid={error ? true : undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Select {...select}>
        <SelectTrigger id={id} className="w-full" aria-invalid={error ? true : undefined} aria-describedby={errorId}>
          <SelectValue placeholder={placeholder} />
        </SelectTrigger>
        <SelectContent position="popper">
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <FieldError id={errorId}>{error}</FieldError>
    </Field>
  );
}
