interface User {
  name: string
  age: number
}

function greet(user: User): string {
  return `Hello, ${user.name} (${user.age})`
}

const message: string = greet({ name: "Ada", age: 36 })
