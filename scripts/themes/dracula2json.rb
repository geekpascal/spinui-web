# dracula2json.rb FILE — Dracula's source YAML to the theme JSON its build
# writes (scripts/generate.js in its repository): !alpha [hex, aa] becomes
# the hex with the alpha appended.
require 'yaml'
require 'json'

text = File.read(ARGV[0])
text = text.gsub(/!alpha\s*\[\s*(\*[A-Z_0-9]+)\s*,\s*([0-9A-Fa-f]+)\s*\]/) { "['__alpha__', #{$1}, '#{$2}']" }
fix = lambda do |v|
  case v
  when Array then v[0] == '__alpha__' ? v[1] + v[2] : v.map { |x| fix.call(x) }
  when Hash then v.each_with_object({}) { |(k, x), h| h[k] = fix.call(x) }
  else v
  end
end
data = fix.call(YAML.safe_load(text, aliases: true))
data.delete('dracula')
puts JSON.pretty_generate(data)
