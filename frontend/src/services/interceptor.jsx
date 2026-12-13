import HttpService from "./htttp.service";

// Adds the bearer token to every request and logs the user out on 401/403.
// Returns a function that removes the interceptors again.
export const setupAxiosInterceptors = (onUnauthenticated) => {
  const onRequestSuccess = (config) => {
    const token = localStorage.getItem("token");
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  };
  const onRequestFail = (error) => Promise.reject(error);

  const requestId = HttpService.addRequestInterceptor(onRequestSuccess, onRequestFail);

  const onResponseSuccess = (response) => response;
  const onResponseFail = (error) => {
    const status = error.status || error.response?.status;
    if (status === 403 || status === 401) {
      onUnauthenticated();
    }
    return Promise.reject(error);
  };
  const responseId = HttpService.addResponseInterceptor(onResponseSuccess, onResponseFail);

  return () => HttpService.removeInterceptors(requestId, responseId);
};
