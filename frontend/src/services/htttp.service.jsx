import Axios from "axios";

const API_URL = import.meta.env.VITE_API_URL || "/api";

export class HttpService {
  _axios = Axios.create({ baseURL: API_URL.endsWith("/") ? API_URL : `${API_URL}/` });

  addRequestInterceptor = (onFulfilled, onRejected) =>
    this._axios.interceptors.request.use(onFulfilled, onRejected);

  addResponseInterceptor = (onFulfilled, onRejected) =>
    this._axios.interceptors.response.use(onFulfilled, onRejected);

  removeInterceptors = (requestId, responseId) => {
    this._axios.interceptors.request.eject(requestId);
    this._axios.interceptors.response.eject(responseId);
  };

  get = async (url) => await this.request(this.getOptionsConfig("get", url));

  post = async (url, data) => await this.request(this.getOptionsConfig("post", url, data));

  put = async (url, data) => await this.request(this.getOptionsConfig("put", url, data));

  patch = async (url, data) => await this.request(this.getOptionsConfig("patch", url, data));

  delete = async (url) => await this.request(this.getOptionsConfig("delete", url));

  getOptionsConfig = (method, url, data) => ({
    method,
    url,
    data,
    headers: {
      "Content-Type": "application/vnd.api+json",
      Accept: "application/vnd.api+json",
    },
  });

  // Resolves with the response body; rejects with the error body (or a
  // generic error object when the API could not be reached).
  request(options) {
    return this._axios
      .request(options)
      .then((res) => res.data)
      .catch((ex) => {
        throw ex.response?.data || { message: ex.message || "Network error" };
      });
  }
}

export default new HttpService();
