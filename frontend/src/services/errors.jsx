// Returns a readable message from any error shape the API sends:
// { message }, { errors: [ { detail } ] } or { errors: { field: [ message ] } }.
export default function firstError(err, fallback = "Something went wrong. Please try again.") {
  if (!err) return fallback;
  if (typeof err.message === "string" && err.message) return err.message;
  const { errors } = err;
  if (Array.isArray(errors) && errors[0]?.detail) return errors[0].detail;
  if (errors && typeof errors === "object") {
    const first = Object.values(errors)[0];
    if (Array.isArray(first) && first[0]) return first[0];
  }
  return fallback;
}
