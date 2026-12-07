const API_BASE = '/api';

export class ApiError extends Error {
  constructor(message, status, fields = null) {
    super(message);
    this.status = status;
    this.fields = fields;
  }
}

// fetch отклоняет промис только при сетевом сбое, поэтому коды 4xx/5xx проверяем вручную.
async function request(path, options = {}) {
  const response = await fetch(`${API_BASE}${path}`, {
    headers: {
      'Content-Type': 'application/json',
      ...options.headers,
    },
    ...options,
  });

  if (response.status === 204) {
    return null;
  }

  const data = await response.json().catch(() => null);
  if (!response.ok) {
    const message = data?.error || `Ошибка запроса (HTTP ${response.status})`;
    throw new ApiError(message, response.status, data?.fields || null);
  }
  return data;
}

export function fetchCategories() {
  return request('/categories');
}

export function fetchProducts(params) {
  // Пустые фильтры не отправляем, чтобы URL оставался чистым и не срабатывала валидация чисел.
  const qs = new URLSearchParams();
  if (params.categoryId) qs.set('category_id', params.categoryId);
  if (params.minPrice !== '') qs.set('min_price', params.minPrice);
  if (params.maxPrice !== '') qs.set('max_price', params.maxPrice);
  if (params.search) qs.set('search', params.search);
  qs.set('page', String(params.page));
  qs.set('limit', String(params.limit));
  return request(`/products?${qs.toString()}`);
}

export function fetchProduct(id) {
  return request(`/products/${id}`);
}

export function createProduct(payload) {
  return request('/products', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateProduct(id, payload) {
  return request(`/products/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteProduct(id) {
  return request(`/products/${id}`, {
    method: 'DELETE',
  });
}
