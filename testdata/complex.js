class Animal {
  constructor(name) {
    this.name = name;
  }

  speak() {
    return `${this.name} makes a noise.`;
  }
}

class Dog extends Animal {
  constructor(name) {
    super(name);
  }

  speak() {
    return `${this.name} barks.`;
  }
}

const d = new Dog("Rex");
console.log(d.speak());

const numbers = [1, 2, 3, 4, 5];
const doubled = numbers.map(n => n * 2);
const sum = doubled.reduce((acc, val) => acc + val, 0);

if (sum > 10) {
  for (let i = 0; i < numbers.length; i++) {
    console.log(numbers[i]);
  }
} else {
  console.log("Sum is small:", sum);
}

try {
  const result = JSON.parse('{"key": "value"}');
  console.log(result.key);
} catch (e) {
  console.log("Parse error:", e.message);
} finally {
  console.log("Done");
}
